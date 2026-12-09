const state = {
  authMode: "register",
  username: "",
  rooms: [],
  activeRoom: null,
  historyPage: 1,
  historyTotalPages: 0,
  historyLoading: false,
  socket: null,
  heartbeat: null,
  reconnectTimer: null,
  reconnectAttempt: 0,
  sessionHeartbeat: null,
  typingTimer: null,
  toastTimer: null,
};

const $ = (selector) => document.querySelector(selector);
const welcome = $("#welcome");
const workspace = $("#workspace");
const loginForm = $("#login-form");
const loginError = $("#login-error");
const roomForm = $("#new-room-form");
const roomError = $("#room-error");

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
  });
  const body = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(body.error || `La solicitud falló (${response.status}).`);
    error.status = response.status;
    error.code = body.code;
    throw error;
  }
  return body;
}

function idempotencyKey() {
  return crypto.randomUUID();
}

function browserSessionID() {
  let sessionID = sessionStorage.getItem("unichat.sessionId");
  if (!sessionID) {
    sessionID = crypto.randomUUID();
    sessionStorage.setItem("unichat.sessionId", sessionID);
  }
  return sessionID;
}

function userSessionPath(username) {
  return `/api/usuarios/${encodeURIComponent(username)}/sesion`;
}

async function claimUserSession(username) {
  await api(userSessionPath(username), {
    method: "POST",
    body: JSON.stringify({ sessionId: browserSessionID() }),
  });
}

async function releaseUserSession(username) {
  await api(userSessionPath(username), {
    method: "DELETE",
    body: JSON.stringify({ sessionId: browserSessionID() }),
  });
}

function releaseUserSessionOnPageHide(username) {
  const sessionID = sessionStorage.getItem("unichat.sessionId");
  if (!username || !sessionID) return;

  fetch(userSessionPath(username), {
    method: "DELETE",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ sessionId: sessionID }),
    keepalive: true,
  }).then((response) => {
    if (!response.ok) console.error(`Session release failed (${response.status}).`);
  }).catch((error) => {
    console.error("Session release failed during page exit.", error);
  });
}

function showToast(message) {
  const toast = $("#toast");
  toast.textContent = message;
  toast.classList.add("show");
  clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => toast.classList.remove("show"), 2800);
}

function setConnection(label, mode = "") {
  const status = $("#connection-state");
  status.className = `connection-state ${mode}`;
  status.querySelector("b").textContent = label;
}

function escapeInitial(value) {
  return Array.from(value.trim())[0]?.toLocaleUpperCase("es") || "U";
}

loginForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  loginError.textContent = "";
  const username = $("#username").value.trim();
  if (!username) return;
  const authMode = state.authMode;
  const button = loginForm.querySelector("button");
  const modeToggle = $("#auth-mode-toggle");
  button.disabled = true;
  modeToggle.disabled = true;
  try {
    if (authMode === "register") {
      await api("/api/usuarios", {
        method: "POST",
        headers: { "Idempotency-Key": idempotencyKey() },
        body: JSON.stringify({ username }),
      });
    } else {
      await api(`/api/usuarios/${encodeURIComponent(username)}`);
    }
    await enterWorkspace(username);
  } catch (error) {
    if (error.code === "username_exists") {
      loginError.textContent = "Ese nombre ya está registrado. Cambia a iniciar sesión para volver a entrar.";
    } else if (error.code === "session_active") {
      loginError.textContent = "Ese usuario ya tiene una sesión activa en otro navegador.";
    } else if (authMode === "login" && error.status === 404) {
      loginError.textContent = "Ese usuario no está registrado. Cambia a registrarse para crear la cuenta.";
    } else {
      loginError.textContent = error.message || "No fue posible conectar con el servicio.";
    }
  } finally {
    button.disabled = false;
    modeToggle.disabled = false;
  }
});

$("#auth-mode-toggle").addEventListener("click", (event) => {
  const isLogin = state.authMode === "register";
  state.authMode = isLogin ? "login" : "register";
  $("#auth-submit-label").textContent = isLogin ? "Iniciar sesión" : "Registrarse y entrar";
  event.currentTarget.textContent = isLogin ? "¿No tienes cuenta? Regístrate" : "¿Ya tienes cuenta? Inicia sesión";
  event.currentTarget.setAttribute("aria-pressed", String(isLogin));
  loginError.textContent = "";
});

async function enterWorkspace(username) {
  await claimUserSession(username);
  state.username = username;
  localStorage.setItem("unichat.username", username);
  $("#profile-name").textContent = username;
  $("#profile-avatar").textContent = escapeInitial(username);
  welcome.classList.add("hidden");
  workspace.classList.remove("hidden");
  startSessionHeartbeat(username);
  try {
    await loadRooms();
  } catch (error) {
    showToast(error.message || "No fue posible cargar las salas.");
  }
}

function stopSessionHeartbeat() {
  clearInterval(state.sessionHeartbeat);
  state.sessionHeartbeat = null;
}

function startSessionHeartbeat(username) {
  stopSessionHeartbeat();
  let renewalPending = false;
  state.sessionHeartbeat = setInterval(async () => {
    if (renewalPending || state.username !== username) return;
    renewalPending = true;
    try {
      await claimUserSession(username);
    } catch (error) {
      if (state.username !== username) return;
      if (error.code === "session_active") {
        stopSessionHeartbeat();
        disconnectSocket();
        state.username = "";
        state.activeRoom = null;
        localStorage.removeItem("unichat.username");
        workspace.classList.add("hidden");
        welcome.classList.remove("hidden");
        $("#username").value = username;
        loginError.textContent = "Esta sesión se abrió en otro navegador. Inicia con otro usuario.";
      } else {
        showToast("No se pudo renovar la sesión. Se intentará de nuevo.");
      }
    } finally {
      renewalPending = false;
    }
  }, 10000);
}

$("#logout").addEventListener("click", async () => {
  const username = state.username;
  stopSessionHeartbeat();
  disconnectSocket();
  state.username = "";
  state.activeRoom = null;
  localStorage.removeItem("unichat.username");
  workspace.classList.add("hidden");
  welcome.classList.remove("hidden");
  $("#username").focus();
  if (username) {
    try {
      await releaseUserSession(username);
    } catch (error) {
      showToast(error.message || "No se pudo liberar la sesión; expirará automáticamente.");
    }
  }
});

window.addEventListener("pagehide", (event) => {
  if (event.persisted) return;
  const username = state.username;
  stopSessionHeartbeat();
  disconnectSocket();
  releaseUserSessionOnPageHide(username);
});

$("#new-room-toggle").addEventListener("click", () => {
  roomForm.classList.toggle("hidden");
  if (!roomForm.classList.contains("hidden")) $("#room-name").focus();
});

roomForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  roomError.textContent = "";
  const name = $("#room-name").value.trim();
  if (!name) return;
  const button = roomForm.querySelector("button");
  button.disabled = true;
  try {
    const room = await api("/api/salas", {
      method: "POST",
      headers: { "Idempotency-Key": idempotencyKey() },
      body: JSON.stringify({ name, notificationsActive: $("#room-notifications").checked }),
    });
    $("#room-name").value = "";
    $("#room-notifications").checked = false;
    roomForm.classList.add("hidden");
    await loadRooms();
    await openRoom(room);
    showToast(`Sala #${room.name} creada.`);
  } catch (error) {
    roomError.textContent = error.status === 409 ? "Ya existe una sala con ese nombre." : error.message;
  } finally {
    button.disabled = false;
  }
});

async function loadRooms() {
  const result = await api("/api/salas");
  state.rooms = [...(result.rooms || [])].sort((a, b) => a.name.localeCompare(b.name));
  renderRooms();
}

function renderRooms() {
  const list = $("#room-list");
  list.replaceChildren();
  for (const room of state.rooms) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = `room-item${state.activeRoom?.id === room.id ? " active" : ""}`;
    button.innerHTML = `<span class="hash">#</span><span class="room-name"></span><span class="room-members">${room.members?.length || 0}</span>`;
    button.querySelector(".room-name").textContent = room.name;
    button.addEventListener("click", () => openRoom(room));
    list.append(button);
  }
  if (!state.rooms.length) {
    const empty = document.createElement("p");
    empty.className = "system-message";
    empty.textContent = "Aún no hay salas. Crea la primera.";
    list.append(empty);
  }
}

async function openRoom(room) {
  setConnection("Conectando");
  try {
    await api(`/api/salas/${encodeURIComponent(room.id)}/unirse`, {
      method: "POST",
      headers: { "Idempotency-Key": idempotencyKey() },
      body: JSON.stringify({ username: state.username }),
    });
    const current = await api(`/api/salas/${encodeURIComponent(room.id)}`);
    state.activeRoom = current;
    state.historyPage = 1;
    state.historyTotalPages = 0;
    renderRooms();
    renderRoomDetails(current);
    $("#active-room-name").textContent = current.name;
    $("#room-subtitle").textContent = `${current.members?.length || 0} integrantes · historial disponible`;
    $("#empty-state").classList.add("hidden");
    $("#conversation").classList.remove("hidden");
    $("#message-list").replaceChildren();
    $("#typing-indicator").textContent = "";
    closeSidebar();
    await loadHistory(current.id);
    connectSocket(current);
  } catch (error) {
    setConnection("Sin conexión", "error");
    showToast(error.message || "No se pudo abrir la sala.");
  }
}

function renderRoomDetails(room) {
  $("#details-room-name").textContent = room.name;
  $("#details-room-description").textContent = `${room.members?.length || 0} integrantes · Sala de conversación`;
  $("#member-count").textContent = room.members?.length || 0;
  const members = $("#member-list");
  members.replaceChildren();
  for (const name of room.members || []) {
    const item = document.createElement("div");
    item.className = "member";
    const avatar = document.createElement("span");
    avatar.className = "avatar";
    avatar.textContent = escapeInitial(name);
    const label = document.createElement("span");
    label.textContent = name;
    item.append(avatar, label);
    members.append(item);
  }
  const toggle = $("#notification-toggle");
  toggle.checked = Boolean(room.notificationsActive);
  toggle.disabled = false;
  $("#notification-label").textContent = toggle.checked ? "Activadas" : "Desactivadas";
}

$("#notification-toggle").addEventListener("change", async (event) => {
  if (!state.activeRoom) return;
  const active = event.target.checked;
  try {
    state.activeRoom = await api(`/api/salas/${encodeURIComponent(state.activeRoom.id)}/notificaciones`, {
      method: "PATCH",
      body: JSON.stringify({ notificationsActive: active }),
    });
    $("#notification-label").textContent = active ? "Activadas" : "Desactivadas";
    showToast(active ? "Notificaciones activadas para la sala." : "Notificaciones desactivadas.");
  } catch (error) {
    event.target.checked = !active;
    showToast(error.message);
  }
});

async function loadHistory(roomID) {
  try {
    const result = await api(`/api/historial/${encodeURIComponent(roomID)}?pagina=1&limite=50`);
    if (state.activeRoom?.id !== roomID) return;
    $("#message-list").replaceChildren();
    state.historyPage = result.pagina || 1;
    state.historyTotalPages = result.totalPaginas || 0;
    for (const message of result.mensajes || []) appendHistoryEvent(message);
    updateHistoryPagination();
  } catch {
    showToast("No se pudo cargar el historial. Puedes seguir conversando.");
  }
}

$("#history-more").addEventListener("click", async () => {
  const roomID = state.activeRoom?.id;
  if (!roomID || state.historyLoading || state.historyPage >= state.historyTotalPages) return;

  state.historyLoading = true;
  const button = $("#history-more");
  button.disabled = true;
  const nextPage = state.historyPage + 1;
  try {
    const result = await api(`/api/historial/${encodeURIComponent(roomID)}?pagina=${nextPage}&limite=50`);
    if (state.activeRoom?.id !== roomID) return;

    const list = $("#message-list");
    const previousHeight = list.scrollHeight;
    const olderMessages = document.createDocumentFragment();
    for (const message of result.mensajes || []) {
      olderMessages.append(createHistoryEvent(message));
    }
    list.prepend(olderMessages);
    list.scrollTop += list.scrollHeight - previousHeight;
    state.historyPage = result.pagina || nextPage;
    state.historyTotalPages = result.totalPaginas || state.historyTotalPages;
    updateHistoryPagination();
  } catch (error) {
    showToast(error.message || "No se pudieron cargar mensajes anteriores.");
  } finally {
    state.historyLoading = false;
    button.disabled = false;
  }
});

function updateHistoryPagination() {
  const button = $("#history-more");
  button.classList.toggle("hidden", state.historyPage >= state.historyTotalPages);
}

function appendHistoryEvent(event) {
  $("#message-list").append(createHistoryEvent(event));
  $("#message-list").scrollTop = $("#message-list").scrollHeight;
}

async function syncRecentHistory(roomID, socket) {
  try {
    const result = await api(`/api/historial/${encodeURIComponent(roomID)}?pagina=1&limite=50`);
    if (state.socket !== socket || state.activeRoom?.id !== roomID) return;

    const list = $("#message-list");
    const wasAtBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 48;
    for (const event of result.mensajes || []) {
      if (hasRenderedEvent(event.eventId)) continue;
      const item = createHistoryEvent(event);
      const eventTime = Date.parse(event.fecha);
      const next = [...list.children].find((existing) => {
        const existingTime = Date.parse(existing.dataset.fecha);
        return Number.isFinite(eventTime) && Number.isFinite(existingTime) && existingTime > eventTime;
      });
      list.insertBefore(item, next || null);
    }
    if (wasAtBottom) list.scrollTop = list.scrollHeight;
  } catch (error) {
    showToast(error.message || "No se pudo sincronizar el historial de la sala.");
  }
}

function hasRenderedEvent(eventID) {
  return Boolean(eventID) && [...$("#message-list").children].some((item) => item.dataset.eventId === eventID);
}

function createHistoryEvent(event) {
  if (event.tipo === "entrada" || event.tipo === "salida") {
    return createRoomActivity(event);
  }
  return createMessage(event);
}

function appendRoomActivity(event) {
  if (hasRenderedEvent(event.eventId)) return;
  const item = createRoomActivity(event);
  const list = $("#message-list");
  list.append(item);
  list.scrollTop = list.scrollHeight;
}

function createRoomActivity(event) {
  const action = event.tipo === "entrada" ? "entró a la sala" : "salió de la sala";
  const date = new Date(event.fecha);
  const time = Number.isNaN(date.getTime())
    ? ""
    : date.toLocaleTimeString("es", { hour: "2-digit", minute: "2-digit" });
  const item = document.createElement("div");
  item.className = "system-message room-activity";
  item.dataset.eventId = event.eventId || "";
  item.dataset.fecha = event.fecha || "";
  item.textContent = `${event.usuario || "Un usuario"} ${action}${time ? ` · ${time}` : ""}`;
  return item;
}

function connectSocket(room) {
  disconnectSocket();
  state.reconnectAttempt = 0;
  openRoomSocket(room);
}

function openRoomSocket(room) {
  const protocol = location.protocol === "https:" ? "wss:" : "ws:";
  const query = new URLSearchParams({ usuario: state.username, sala: room.id });
  const socket = new WebSocket(`${protocol}//${location.host}/ws?${query}`);
  state.socket = socket;
  let lastHeartbeatAck = Date.now();
  let lastHeartbeatSent = 0;
  const sendHeartbeat = () => {
    if (socket.readyState !== WebSocket.OPEN) return;
    lastHeartbeatSent = Date.now();
    socket.send(JSON.stringify({ type: "heartbeat" }));
  };
  socket.addEventListener("open", () => {
    if (state.socket !== socket || state.activeRoom?.id !== room.id) {
      socket.close();
      return;
    }
    const reconnected = state.reconnectAttempt > 0;
    state.reconnectAttempt = 0;
    setConnection("En vivo", "connected");
    sendHeartbeat();
    state.heartbeat = setInterval(() => {
      if (socket.readyState !== WebSocket.OPEN) return;
      const now = Date.now();
      if (now - lastHeartbeatAck > 30000) {
        clearInterval(state.heartbeat);
        state.heartbeat = null;
        scheduleSocketReconnect(room, socket);
        socket.close();
        return;
      }
      if (now - lastHeartbeatSent >= 10000) sendHeartbeat();
    }, 5000);
    if (reconnected) void syncRecentHistory(room.id, socket);
  });
  socket.addEventListener("message", (event) => {
    let message;
    try { message = JSON.parse(event.data); } catch { return; }
    if (state.socket !== socket || state.activeRoom?.id !== room.id) return;
    if (message.type === "heartbeat_ack") {
      lastHeartbeatAck = Date.now();
      return;
    }
    if (message.type === "message") appendMessage(message);
    if (message.type === "activity") appendRoomActivity(message);
    if (message.type === "presence" && state.socket === socket && state.activeRoom?.id === message.sala) {
      renderPresence(message.usuarios || []);
    }
    if (message.type === "typing" && message.usuario !== state.username) {
      $("#typing-indicator").textContent = `${message.usuario} está escribiendo…`;
      clearTimeout(state.typingTimer);
      state.typingTimer = setTimeout(() => { $("#typing-indicator").textContent = ""; }, 1800);
    }
    if (message.type === "error") showToast(message.message || "No se pudo procesar la acción.");
  });
  socket.addEventListener("close", () => {
    if (state.socket === socket) {
      clearInterval(state.heartbeat);
      state.heartbeat = null;
      scheduleSocketReconnect(room, socket);
    }
  });
  socket.addEventListener("error", () => {
    if (state.socket === socket) setConnection("Reconectando…", "error");
  });
}

function scheduleSocketReconnect(room, socket) {
  if (state.reconnectTimer || state.socket !== socket || state.activeRoom?.id !== room.id || !state.username) return;
  const delay = Math.min(1000 * (2 ** state.reconnectAttempt), 15000);
  state.reconnectAttempt += 1;
  setConnection("Reconectando…", "error");
  state.reconnectTimer = setTimeout(() => {
    state.reconnectTimer = null;
    if (state.socket !== socket || state.activeRoom?.id !== room.id || !state.username) return;
    openRoomSocket(room);
  }, delay);
}

function disconnectSocket() {
  clearInterval(state.heartbeat);
  state.heartbeat = null;
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = null;
  state.reconnectAttempt = 0;
  if (state.socket) {
    const socket = state.socket;
    state.socket = null;
    socket.close();
  }
}

function renderPresence(onlineUsers) {
  const online = new Set(onlineUsers);
  $("#room-subtitle").textContent = `${online.size} en línea · ${state.activeRoom?.members?.length || 0} integrantes`;
  for (const member of $("#member-list").children) {
    const name = member.lastChild.textContent;
    const avatar = member.querySelector(".avatar");
    avatar.style.boxShadow = online.has(name) ? "0 0 0 2px #28b894" : "";
  }
}

function appendMessage(message) {
  if (hasRenderedEvent(message.eventId)) return;
  const item = createMessage(message);
  const list = $("#message-list");
  list.append(item);
  list.scrollTop = list.scrollHeight;
}

function createMessage(message) {
  const item = document.createElement("article");
  item.className = "message";
  item.dataset.eventId = message.eventId || "";
  item.dataset.fecha = message.fecha || "";
  const avatar = document.createElement("div");
  avatar.className = "message-avatar";
  avatar.textContent = escapeInitial(message.usuario || "?");
  const body = document.createElement("div");
  body.className = "message-body";
  const meta = document.createElement("div");
  meta.className = "message-meta";
  const author = document.createElement("strong");
  author.textContent = message.usuario || "Usuario";
  const time = document.createElement("time");
  const date = new Date(message.fecha);
  time.textContent = Number.isNaN(date.getTime()) ? "" : date.toLocaleTimeString("es", { hour: "2-digit", minute: "2-digit" });
  const text = document.createElement("p");
  text.className = "message-text";
  text.textContent = message.mensaje || "";
  meta.append(author, time);
  body.append(meta, text);
  item.append(avatar, body);
  return item;
}

$("#message-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const input = $("#message-input");
  const message = input.value.trim();
  if (!message) return;
  if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
    showToast("El chat se está reconectando. Espera a que vuelva a estar en vivo para enviar.");
    return;
  }
  state.socket.send(JSON.stringify({ type: "message", message, clientMessageId: idempotencyKey() }));
  input.value = "";
  input.style.height = "auto";
});

$("#message-input").addEventListener("input", (event) => {
  const input = event.target;
  input.style.height = "auto";
  input.style.height = `${Math.min(input.scrollHeight, 100)}px`;
  if (state.socket?.readyState === WebSocket.OPEN) state.socket.send(JSON.stringify({ type: "typing" }));
});

$("#message-input").addEventListener("keydown", (event) => {
  if (event.key === "Enter" && !event.shiftKey) {
    event.preventDefault();
    $("#message-form").requestSubmit();
  }
});

function closeSidebar() { $(".sidebar").classList.remove("open"); }
$("#open-sidebar").addEventListener("click", () => $(".sidebar").classList.add("open"));
$("#close-sidebar").addEventListener("click", closeSidebar);

const previousUser = localStorage.getItem("unichat.username");
if (previousUser) {
  $("#username").value = previousUser;
  enterWorkspace(previousUser).catch((error) => {
    if (error.code === "session_active") {
      loginError.textContent = "Este usuario ya tiene una sesión activa en otro navegador. Cierra esa sesión y vuelve a cargar.";
    } else if (error.status === 404) {
      localStorage.removeItem("unichat.username");
      loginError.textContent = "Ese usuario ya no está registrado. Elige otro nombre.";
    } else {
      loginError.textContent = error.message || "No se pudo reanudar la sesión.";
    }
  });
}
