param(
	[string]$BaseUrl = "http://localhost:8080"
)

$ErrorActionPreference = "Stop"
$BaseUrl = $BaseUrl.TrimEnd("/")
$suffix = [guid]::NewGuid().ToString("N").Substring(0, 10)
$username = "smoke-$suffix"
$secondUsername = "smoke-peer-$suffix"
$roomName = "smoke-$suffix"

function Invoke-IdempotentPost {
	param(
		[string]$Path,
		[string]$Key,
		[string]$Body
	)

	Invoke-RestMethod `
		-Uri "$BaseUrl$Path" `
		-Method Post `
		-Headers @{ "Idempotency-Key" = $Key } `
		-ContentType "application/json" `
		-Body $Body `
		-TimeoutSec 10
}

function Assert-SameResponse {
	param(
		[object]$First,
		[object]$Retry,
		[string]$Operation
	)

	$firstJson = ConvertTo-Json -InputObject $First -Depth 10 -Compress
	$retryJson = ConvertTo-Json -InputObject $Retry -Depth 10 -Compress
	if ($firstJson -cne $retryJson) {
		throw "$Operation retry returned a different response."
	}
}

function Connect-TestWebSocket {
	param([string]$Username, [string]$Room)

	$base = [Uri]$BaseUrl
	$scheme = if ($base.Scheme -eq "https") { "wss" } else { "ws" }
	$uri = [Uri]::new("${scheme}://$($base.Authority)/ws?usuario=$([Uri]::EscapeDataString($Username))&sala=$([Uri]::EscapeDataString($Room))")
	$socket = [System.Net.WebSockets.ClientWebSocket]::new()
	[void]$socket.ConnectAsync($uri, [Threading.CancellationToken]::None).GetAwaiter().GetResult()
	return $socket
}

function Send-TestWebSocketFrame {
	param([System.Net.WebSockets.ClientWebSocket]$Socket, [object]$Frame)

	$bytes = [Text.Encoding]::UTF8.GetBytes(($Frame | ConvertTo-Json -Compress -Depth 5))
	$segment = [System.ArraySegment[byte]]::new($bytes)
	[void]$Socket.SendAsync($segment, [System.Net.WebSockets.WebSocketMessageType]::Text, $true, [Threading.CancellationToken]::None).GetAwaiter().GetResult()
}

function Receive-TestWebSocketType {
	param(
		[System.Net.WebSockets.ClientWebSocket]$Socket,
		[string]$Type,
		[int]$TimeoutSeconds = 10
	)

	$buffer = New-Object byte[] 8192
	$timeout = [System.Threading.CancellationTokenSource]::new()
	$timeout.CancelAfter([TimeSpan]::FromSeconds($TimeoutSeconds))
	try {
		while ($true) {
			$builder = [Text.StringBuilder]::new()
			do {
				$segment = [System.ArraySegment[byte]]::new($buffer)
				$result = $Socket.ReceiveAsync($segment, $timeout.Token).GetAwaiter().GetResult()
				if ($result.MessageType -eq [System.Net.WebSockets.WebSocketMessageType]::Close) {
					throw "WebSocket closed before receiving a $Type frame."
				}
				[void]$builder.Append([Text.Encoding]::UTF8.GetString($buffer, 0, $result.Count))
			} while (-not $result.EndOfMessage)
			$frame = $builder.ToString() | ConvertFrom-Json
			if ($frame.type -eq $Type) {
				return $frame
			}
			if ($frame.type -eq "error") {
				throw "WebSocket returned an error: $($frame.message)"
			}
		}
	} finally {
		$timeout.Dispose()
	}
}

$health = Invoke-RestMethod -Uri "$BaseUrl/health" -TimeoutSec 10
if ($health.estado -ne "UP") {
	throw "Gateway health check did not report UP."
}

$userBody = @{ username = $username } | ConvertTo-Json -Compress
$userKey = [guid]::NewGuid().ToString()
$createdUser = Invoke-IdempotentPost -Path "/api/usuarios" -Key $userKey -Body $userBody
$retriedUser = Invoke-IdempotentPost -Path "/api/usuarios" -Key $userKey -Body $userBody
Assert-SameResponse -First $createdUser -Retry $retriedUser -Operation "User registration"

$peerBody = @{ username = $secondUsername } | ConvertTo-Json -Compress
$peerKey = [guid]::NewGuid().ToString()
$null = Invoke-IdempotentPost -Path "/api/usuarios" -Key $peerKey -Body $peerBody
$userReplicas = [System.Collections.Generic.HashSet[string]]::new()
for ($attempt = 0; $attempt -lt 12; $attempt++) {
	$foundUser = Invoke-RestMethod -Uri "$BaseUrl/api/usuarios/$username" -TimeoutSec 10
	if ($foundUser.user.username -ne $username) {
		throw "User lookup did not return the registered user from every replica."
	}
	[void]$userReplicas.Add($foundUser.instance)
}
if ($userReplicas.Count -lt 2) {
	throw "Expected shared user lookup to succeed on both replicas; observed: $($userReplicas -join ', ')."
}

$roomBody = @{ name = $roomName; notificationsActive = $true } | ConvertTo-Json -Compress
$roomKey = [guid]::NewGuid().ToString()
$createdRoom = Invoke-IdempotentPost -Path "/api/salas" -Key $roomKey -Body $roomBody
$retriedRoom = Invoke-IdempotentPost -Path "/api/salas" -Key $roomKey -Body $roomBody
Assert-SameResponse -First $createdRoom -Retry $retriedRoom -Operation "Room creation"

$roomList = Invoke-RestMethod -Uri "$BaseUrl/api/salas" -TimeoutSec 10
$matchingRooms = @($roomList.rooms | Where-Object { $_.name -eq $roomName })
if ($matchingRooms.Count -ne 1) {
	throw "Expected exactly one room named $roomName; found $($matchingRooms.Count)."
}

$roomDetails = Invoke-RestMethod -Uri "$BaseUrl/api/salas/$roomName" -TimeoutSec 10
if (-not $roomDetails.notificationsActive) {
	throw "Room notification preference was not returned."
}

$sockets = @()
try {
	foreach ($member in @($username, $secondUsername)) {
		$joinBody = @{ username = $member } | ConvertTo-Json -Compress
		$joinKey = [guid]::NewGuid().ToString()
		$joinedRoom = Invoke-IdempotentPost -Path "/api/salas/$roomName/unirse" -Key $joinKey -Body $joinBody
		if ($member -eq $username) {
			$retriedJoin = Invoke-IdempotentPost -Path "/api/salas/$roomName/unirse" -Key $joinKey -Body $joinBody
			Assert-SameResponse -First $joinedRoom -Retry $retriedJoin -Operation "Joining a room"
		}
	}

	$sockets += Connect-TestWebSocket -Username $username -Room $roomName
	$sockets += Connect-TestWebSocket -Username $secondUsername -Room $roomName
	$clientMessageId = [guid]::NewGuid().ToString()
	$chatFrame = @{ type = "message"; message = "mensaje de prueba $suffix"; clientMessageId = $clientMessageId }
	Send-TestWebSocketFrame -Socket $sockets[0] -Frame $chatFrame
	Send-TestWebSocketFrame -Socket $sockets[0] -Frame $chatFrame
	$sent = Receive-TestWebSocketType -Socket $sockets[0] -Type "message"
	$received = Receive-TestWebSocketType -Socket $sockets[1] -Type "message"
	if (-not $sent.eventId -or $sent.eventId -ne $received.eventId) {
		throw "Chat message was not delivered consistently across WebSocket instances."
	}

	$history = $null
	$deadline = (Get-Date).AddSeconds(15)
	do {
		Start-Sleep -Milliseconds 500
		$history = Invoke-RestMethod -Uri "$BaseUrl/api/historial/$roomName`?pagina=1&limite=50" -TimeoutSec 10
	} while (-not (@($history.mensajes | Where-Object { $_.eventId -eq $sent.eventId }).Count) -and (Get-Date) -lt $deadline)
	$matchingEvents = @($history.mensajes | Where-Object { $_.eventId -eq $sent.eventId })
	if ($matchingEvents.Count -ne 1) {
		throw "Expected one history event for the idempotent chat message; found $($matchingEvents.Count)."
	}
} finally {
	foreach ($socket in $sockets) {
		if ($socket.State -eq [System.Net.WebSockets.WebSocketState]::Open) {
			[void]$socket.CloseOutputAsync([System.Net.WebSockets.WebSocketCloseStatus]::NormalClosure, "smoke test complete", [Threading.CancellationToken]::None).GetAwaiter().GetResult()
		}
		$socket.Dispose()
	}
}

$activityHistory = $null
$entryEvents = @()
$exitEvents = @()
$activityDeadline = (Get-Date).AddSeconds(15)
do {
	Start-Sleep -Milliseconds 500
	$activityHistory = Invoke-RestMethod -Uri "$BaseUrl/api/historial/$roomName`?pagina=1&limite=50" -TimeoutSec 10
	$roomEvents = @($activityHistory.mensajes)
	$entryEvents = @($roomEvents | Where-Object { $_.tipo -eq "entrada" -and $_.usuario -in @($username, $secondUsername) })
	$exitEvents = @($roomEvents | Where-Object { $_.tipo -eq "salida" -and $_.usuario -in @($username, $secondUsername) })
} while (($entryEvents.Count -lt 2 -or $exitEvents.Count -lt 2) -and (Get-Date) -lt $activityDeadline)
if ($entryEvents.Count -ne 2 -or $exitEvents.Count -ne 2) {
	throw "Expected two room entries and two exits in history; found $($entryEvents.Count) entries and $($exitEvents.Count) exits."
}
foreach ($member in @($username, $secondUsername)) {
	if (@($entryEvents | Where-Object { $_.usuario -eq $member }).Count -ne 1) {
		throw "Expected one room-entry event for $member."
	}
	if (@($exitEvents | Where-Object { $_.usuario -eq $member }).Count -ne 1) {
		throw "Expected one room-exit event for $member."
	}
}

Write-Output "Gateway health: OK ($($health.instancia))"
Write-Output "User registration and retry: OK ($username)"
Write-Output "Shared user lookup across replicas: OK ($($userReplicas -join ', '))"
Write-Output "Room creation, listing and retry: OK ($roomName)"
Write-Output "Room notifications and join idempotency: OK"
Write-Output "WebSocket chat, cross-instance delivery, idempotency and history: OK"
Write-Output "Room entry and exit history: OK ($($entryEvents.Count) entries, $($exitEvents.Count) exits)"
