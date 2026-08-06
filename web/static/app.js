const COLORS = { red: "#e63946", yellow: "#f4c430", green: "#2a9d5c" };
const NEXT = { red: "yellow", yellow: "green", green: "red" };

const map = L.map("map").setView([53.3498, -6.2603], 13); // Dublin city centre

L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png", {
  maxZoom: 19,
  attribution: "&copy; OpenStreetMap contributors",
}).addTo(map);

const markersById = new Map();

function markerIcon(status) {
  const color = COLORS[status] || COLORS.red;
  return L.divIcon({
    className: "",
    html: `<div style="
      width: 16px; height: 16px; border-radius: 50%;
      background: ${color}; border: 2px solid white;
      box-shadow: 0 0 3px rgba(0,0,0,0.5);
    "></div>`,
    iconSize: [16, 16],
    iconAnchor: [8, 8],
    popupAnchor: [0, -8],
  });
}

function popupHtml(r) {
  return `<b>${escapeHtml(r.name)}</b>${r.cuisine ? escapeHtml(r.cuisine) + "<br>" : ""}
    <span class="popup-hint">Click the marker to cycle status</span>`;
}

function tooltipHtml(r) {
  return `<b>${escapeHtml(r.name)}</b>${r.address ? "<br>" + escapeHtml(r.address) : ""}`;
}

function escapeHtml(s) {
  const div = document.createElement("div");
  div.textContent = s;
  return div.innerHTML;
}

async function loadRestaurants() {
  const res = await fetch("/api/restaurants");
  if (!res.ok) {
    console.error("failed to load restaurants", res.status);
    return;
  }
  const restaurants = await res.json();
  for (const r of restaurants || []) {
    const marker = L.marker([r.lat, r.lon], { icon: markerIcon(r.status) })
      .addTo(map)
      .bindPopup(popupHtml(r))
      .bindTooltip(tooltipHtml(r), { direction: "top", offset: [0, -8] });
    marker.on("click", () => cycleStatus(r.id, marker));
    markersById.set(r.id, marker);
  }
}

async function cycleStatus(id, marker) {
  const res = await fetch(`/api/restaurants/${id}/cycle`, { method: "POST" });
  if (!res.ok) {
    console.error("failed to update status", res.status);
    return;
  }
  const { status } = await res.json();
  marker.setIcon(markerIcon(status));
}

loadRestaurants();
