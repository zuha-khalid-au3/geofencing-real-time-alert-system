import React, { useEffect, useRef } from 'react';
import L from 'leaflet';
import 'leaflet/dist/leaflet.css';

const ZONE_COLORS = {
  restricted_zone: '#ff647c',
  delivery_zone: '#50e1d2',
  toll_zone: '#ff9d5c',
  customer_area: '#75d896',
};

function vehicleIcon(label, active) {
  return L.divIcon({
    className: 'vehicle-marker' + (active ? ' active' : ''),
    html: `<div class="vehicle-pin${active ? ' active' : ''}"><span>${label}</span></div>`,
    iconSize: [28, 28],
    iconAnchor: [14, 14],
  });
}

function draftIcon() {
  return L.divIcon({
    className: 'draft-marker',
    html: '<div class="draft-pin"></div>',
    iconSize: [12, 12],
    iconAnchor: [6, 6],
  });
}

function collectBounds(points) {
  if (!points.length) return null;
  return L.latLngBounds(points);
}

/**
 * Interactive Leaflet board.
 * mode: 'view' | 'draw' | 'locate'
 */
export default function MapBoard({
  geofences = [],
  vehicles = [],
  highlightId,
  focusGeofenceIds = [],
  selectedVehicleId,
  mode = 'view',
  draftPoints = [],
  onMapClick,
  height = 360,
}) {
  const host = useRef(null);
  const mapRef = useRef(null);
  const layersRef = useRef({ zones: null, vehicles: null, draft: null });
  const clickRef = useRef(onMapClick);
  clickRef.current = onMapClick;

  const focusKey = (focusGeofenceIds || []).join('|');

  useEffect(() => {
    if (!host.current || mapRef.current) return;
    const map = L.map(host.current, {
      zoomControl: true,
      attributionControl: true,
    }).setView([28.617, 77.215], 13);
    L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19,
      attribution: '&copy; OpenStreetMap',
    }).addTo(map);
    layersRef.current.zones = L.layerGroup().addTo(map);
    layersRef.current.vehicles = L.layerGroup().addTo(map);
    layersRef.current.draft = L.layerGroup().addTo(map);
    map.on('click', (e) => {
      if (clickRef.current) clickRef.current(e.latlng.lat, e.latlng.lng);
    });
    mapRef.current = map;
    const ro = new ResizeObserver(() => map.invalidateSize());
    ro.observe(host.current);
    const t = setTimeout(() => map.invalidateSize(), 80);
    return () => {
      clearTimeout(t);
      ro.disconnect();
      map.remove();
      mapRef.current = null;
    };
  }, []);

  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    map.getContainer().style.cursor = mode === 'view' ? '' : 'crosshair';
  }, [mode]);

  // Draw zones + markers
  useEffect(() => {
    const map = mapRef.current;
    const zones = layersRef.current.zones;
    const vehLayer = layersRef.current.vehicles;
    if (!map || !zones || !vehLayer) return;

    zones.clearLayers();
    vehLayer.clearLayers();

    const focusSet = focusGeofenceIds?.length ? new Set(focusGeofenceIds) : null;
    const cameraPoints = [];

    geofences.forEach((g) => {
      const latlngs = (g.coordinates || []).map(([lat, lng]) => [lat, lng]);
      if (latlngs.length < 3) return;
      const focused = focusSet ? focusSet.has(g.id) : !selectedVehicleId;
      const hot = highlightId === g.id || (focusSet ? focusSet.has(g.id) : false);
      const color = ZONE_COLORS[g.category] || '#50e1d2';
      // In locate/draw modes polygons must NOT capture clicks — otherwise
      // map.on('click') never fires when clicking "inside" a zone.
      const allowMapClicks = mode === 'locate' || mode === 'draw';
      const poly = L.polygon(latlngs, {
        color,
        weight: hot ? 4 : focused ? 2 : 1,
        fillColor: color,
        fillOpacity: hot ? 0.38 : focused ? 0.16 : 0.04,
        opacity: hot || focused ? 1 : 0.25,
        interactive: !allowMapClicks,
      });
      if (!allowMapClicks) {
        poly.bindPopup(
          `<b>${g.name}</b><br/>${(g.category || '').replace('_', ' ')}${
            focusSet?.has(g.id) ? '<br/><em>Linked to selected vehicle</em>' : ''
          }`
        );
      }
      poly.addTo(zones);

      if (!focusSet || focusSet.has(g.id)) {
        latlngs.forEach((p) => cameraPoints.push(p));
      }
    });

    vehicles.forEach((v) => {
      if (!v.current_location) return;
      if (selectedVehicleId && v.id !== selectedVehicleId) return;
      const { latitude: lat, longitude: lng } = v.current_location;
      const active = v.id === selectedVehicleId;
      L.marker([lat, lng], { icon: vehicleIcon((v.vehicle_number || '?').slice(0, 3), active) })
        .bindPopup(`<b>${v.vehicle_number}</b><br/>${v.driver_name || ''}<br/>${lat.toFixed(5)}, ${lng.toFixed(5)}`)
        .addTo(vehLayer);
      if (active || !selectedVehicleId) cameraPoints.push([lat, lng]);
    });

    const bounds = collectBounds(cameraPoints);
    const runFit = () => {
      map.invalidateSize();
      if (!bounds) return;
      try {
        map.fitBounds(bounds, {
          padding: [40, 40],
          maxZoom: focusSet ? 16 : 14,
          animate: true,
        });
      } catch {
        /* ignore */
      }
    };
    // Leaflet needs a tick after tab/layout changes
    const t1 = setTimeout(runFit, 50);
    const t2 = setTimeout(runFit, 250);
    return () => {
      clearTimeout(t1);
      clearTimeout(t2);
    };
  }, [geofences, vehicles, highlightId, mode, selectedVehicleId, focusKey]);

  useEffect(() => {
    const group = layersRef.current.draft;
    if (!group) return;
    group.clearLayers();
    if (!draftPoints.length) return;
    draftPoints.forEach(([lat, lng]) => {
      L.marker([lat, lng], { icon: draftIcon() }).addTo(group);
    });
    if (draftPoints.length > 1) {
      L.polyline(draftPoints, { color: '#50e1d2', dashArray: '6 6', weight: 2 }).addTo(group);
    }
  }, [draftPoints]);

  return (
    <div className={`map-board mode-${mode}`} style={{ height }}>
      <div ref={host} className="leaflet-host" />
    </div>
  );
}
