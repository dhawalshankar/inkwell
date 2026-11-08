import L from "leaflet";
import "leaflet/dist/leaflet.css";
import iconRetinaUrl from "leaflet/dist/images/marker-icon-2x.png";
import iconUrl from "leaflet/dist/images/marker-icon.png";
import shadowUrl from "leaflet/dist/images/marker-shadow.png";
import { useEffect, useRef } from "react";
import { useNavigate } from "react-router";
import { de } from "../../i18n/de";

const t = de.community.map;

export type MapStore = { id: number; name: string; city: string; lat: number; lng: number };

// Leaflet finds its default icon through a CSS path guess that breaks once
// bundled, so the marker uses the bundled images directly.
const icon = L.icon({ iconUrl, iconRetinaUrl, shadowUrl, iconSize: [25, 41], iconAnchor: [12, 41], popupAnchor: [1, -34], shadowSize: [41, 41] });

const germany: L.LatLngBoundsExpression = [
  [47.2, 5.8],
  [55.1, 15.1],
];

export default function StoreMap({ stores }: { stores: MapStore[] }) {
  const el = useRef<HTMLDivElement>(null);
  const navigate = useNavigate();
  useEffect(() => {
    if (!el.current) return;
    const map = L.map(el.current, { scrollWheelZoom: false });
    L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
      maxZoom: 19,
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
    }).addTo(map);
    const points: L.LatLngExpression[] = [];
    for (const s of stores) {
      const link = document.createElement("a");
      link.href = `/community/stores/${s.id}`;
      link.textContent = t.toStore(s.name);
      link.addEventListener("click", (e) => {
        e.preventDefault();
        navigate(`/community/stores/${s.id}`);
      });
      const popup = document.createElement("div");
      const city = document.createElement("div");
      city.textContent = s.city;
      popup.append(link, city);
      L.marker([s.lat, s.lng], { icon, title: s.name, alt: s.name }).bindPopup(popup).addTo(map);
      points.push([s.lat, s.lng]);
    }
    if (points.length > 1) map.fitBounds(L.latLngBounds(points), { padding: [32, 32], maxZoom: 12 });
    else if (points.length === 1) map.setView(points[0], 12);
    else map.fitBounds(germany);
    return () => void map.remove();
  }, [stores, navigate]);
  return <div ref={el} role="region" aria-label={t.label} className="isolate h-96 w-full overflow-hidden rounded-xl border border-border" />;
}
