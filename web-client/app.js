const state = {
  username: "",
  rooms: [],
  activeRoom: null,
  socket: null,
  heartbeat: null,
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
    throw error;
  }
  return body;
}

function idempotencyKey() {
  return crypto.randomUUID();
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
  const button = loginForm.querySelector("button");
  button.disabled = true;
  try {
    await api("/api/usuarios", {
      method: "POST",
      headers: { "Idempotency-Key": idempotencyKey() },
      body: JSON.stringify({ username }),
    });
    await enterWorkspace(username);
  } catch (error) {
    if (error.status === 409) {
      try {
        await api(`/api/usuarios/${encodeURIComponent(username)}`);
        await enterWorkspace(username);
      } catch {
        loginError.textContent = "No fue posible verificar el usuario. Intenta de nuevo.";
      }
    } else {
      loginError.textContent = error.message || "No fue posible conectar con el servicio.";
    }
  } finally {
    button.disabled = false;
  }
});

async function enterWorkspace(username) {
  state.username = username;
  localStorage.setItem("unichat.username", username);
  $("#profile-name").textContent = username;
  $("#profile-avatar").textContent = escapeInitial(username);
  welcome.classList.add("hidden");
  workspace.classList.remove("hidden");
  try {
    await loadRooms();
  } catch (error) {
    showToast(error.message || "No fue posible cargar las salas.");
  }
}

$("#logout").addEventListener("click", () => {
  disconnectSocket();
  state.username = "";
  state.activeRoom = null;
  localStorage.removeItem("unichat.username");
  workspace.classList.add("hidden");
  welcome.classList.remove("hidden");
  $("#username").focus();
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
    $("#message-list").replaceChildren();
    for (const message of result.mensajes || []) appendHistoryEvent(message);
  } catch {
    showToast("No se pudo cargar el historial. Puedes seguir conversando.");
  }
}

function appendHistoryEvent(event) {
  if (event.tipo === "entrada" || event.tipo === "salida") {
    appendRoomActivity(event);
    return;
  }
  appendMessage(event);
}

function appendRoomActivity(event) {
  const action = event.tipo === "entrada" ? "entró a la sala" : "salió de la sala";
  const date = new Date(event.fecha);
  const time = Number.isNaN(date.getTime())
    ? ""
    : date.toLocaleTimeString("es", { hour: "2-digit", minute: "2-digit" });
  const item = document.createElement("div");
  item.className = "system-message room-activity";
  item.textContent = `${event.usuario || "Un usuario"} ${action}${time ? ` · ${time}` : ""}`;
  const list = $("#message-list");
  list.append(item);
  list.scrollTop = list.scrollHeight;
}

function connectSocket(room) {
  disconnectSocket();
  const protocol = location.protocol === "https:" ? "wss:" : "ws:";
  const query = new URLSearchParams({ usuario: state.username, sala: room.id });
  const socket = new WebSocket(`${protocol}//${location.host}/ws?${query}`);
  state.socket = socket;
  socket.addEventListener("open", () => {
    setConnection("En vivo", "connected");
    socket.send(JSON.stringify({ type: "heartbeat" }));
    state.heartbeat = setInterval(() => {
      if (socket.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: "heartbeat" }));
    }, 10000);
  });
  socket.addEventListener("message", (event) => {
    let message;
    try { message = JSON.parse(event.data); } catch { return; }
    if (message.type === "message") appendMessage(message);
    if (message.type === "activity") appendRoomActivity(message);
    if (message.type === "presence") renderPresence(message.usuarios || []);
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
      setConnection("Desconectado", "error");
    }
  });
  socket.addEventListener("error", () => setConnection("Error de conexión", "error"));
}

function disconnectSocket() {
  clearInterval(state.heartbeat);
  if (state.socket) {
    state.socket.close();
    state.socket = null;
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
  const list = $("#message-list");
  const item = document.createElement("article");
  item.className = "message";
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
  list.append(item);
  list.scrollTop = list.scrollHeight;
}

$("#message-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const input = $("#message-input");
  const message = input.value.trim();
  if (!message) return;
  if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
    showToast("El chat está desconectado. Selecciona de nuevo la sala.");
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
  api(`/api/usuarios/${encodeURIComponent(previousUser)}`)
    .then(() => enterWorkspace(previousUser))
    .catch(() => localStorage.removeItem("unichat.username"));
}
