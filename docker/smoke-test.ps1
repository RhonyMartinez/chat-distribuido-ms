param(
	[string]$BaseUrl = "http://localhost:8080"
)

$ErrorActionPreference = "Stop"
$BaseUrl = $BaseUrl.TrimEnd("/")
$suffix = [guid]::NewGuid().ToString("N").Substring(0, 10)
$username = "smoke-$suffix"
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

$health = Invoke-RestMethod -Uri "$BaseUrl/health" -TimeoutSec 10
if ($health.estado -ne "UP") {
	throw "Gateway health check did not report UP."
}

$userBody = @{ username = $username } | ConvertTo-Json -Compress
$userKey = [guid]::NewGuid().ToString()
$createdUser = Invoke-IdempotentPost -Path "/api/usuarios" -Key $userKey -Body $userBody
$retriedUser = Invoke-IdempotentPost -Path "/api/usuarios" -Key $userKey -Body $userBody
Assert-SameResponse -First $createdUser -Retry $retriedUser -Operation "User registration"

$roomBody = @{ name = $roomName } | ConvertTo-Json -Compress
$roomKey = [guid]::NewGuid().ToString()
$createdRoom = Invoke-IdempotentPost -Path "/api/salas" -Key $roomKey -Body $roomBody
$retriedRoom = Invoke-IdempotentPost -Path "/api/salas" -Key $roomKey -Body $roomBody
Assert-SameResponse -First $createdRoom -Retry $retriedRoom -Operation "Room creation"

$roomList = Invoke-RestMethod -Uri "$BaseUrl/api/salas" -TimeoutSec 10
$matchingRooms = @($roomList.rooms | Where-Object { $_.name -eq $roomName })
if ($matchingRooms.Count -ne 1) {
	throw "Expected exactly one room named $roomName; found $($matchingRooms.Count)."
}

$joinBody = @{ username = $username } | ConvertTo-Json -Compress
$joinKey = [guid]::NewGuid().ToString()
$joinedRoom = Invoke-IdempotentPost -Path "/api/salas/$roomName/unirse" -Key $joinKey -Body $joinBody
$retriedJoin = Invoke-IdempotentPost -Path "/api/salas/$roomName/unirse" -Key $joinKey -Body $joinBody
Assert-SameResponse -First $joinedRoom -Retry $retriedJoin -Operation "Joining a room"

Write-Output "Gateway health: OK ($($health.instancia))"
Write-Output "User registration and retry: OK ($username)"
Write-Output "Room creation, listing and retry: OK ($roomName)"
Write-Output "Room join and retry: OK"
