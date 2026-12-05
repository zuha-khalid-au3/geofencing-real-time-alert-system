import React, { useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import MapBoard from './MapBoard.jsx';
import './styles.css';

const API = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/$/, '');
const API_KEY = import.meta.env.VITE_API_KEY || '';
const categories = ['delivery_zone', 'restricted_zone', 'toll_zone', 'customer_area'];

async function api(path, opts = {}) {
  const headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) };
  if (API_KEY) headers['X-API-Key'] = API_KEY;
  const r = await fetch(API + path, { ...opts, headers });
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || 'Request failed');
  return data;
}

function closePolygon(points) {
  if (points.length < 3) throw new Error('Draw at least 3 points on the map');
  const first = points[0];
  const last = points[points.length - 1];
  if (first[0] === last[0] && first[1] === last[1]) return points;
  return [...points, first];
}

function Card({ title, children, accent = '', action }) {
  return (
    <section className={'card ' + accent}>
      <div className="card-title">
        <h2>{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}

function App() {
  const [geofences, setGeofences] = useState([]);
  const [vehicles, setVehicles] = useState([]);
  const [alerts, setAlerts] = useState([]);
  const [history, setHistory] = useState([]);
  const [live, setLive] = useState([]);
  const [toast, setToast] = useState(null);
  const [busy, setBusy] = useState(false);
  const [tab, setTab] = useState('overview');
  const [highlightId, setHighlightId] = useState(null);
  const [categoryFilter, setCategoryFilter] = useState('');
  const [draftPoints, setDraftPoints] = useState([]);
  const [drawing, setDrawing] = useState(false);
  const [locateVehicle, setLocateVehicle] = useState('');
  const [clickCoords, setClickCoords] = useState(null);
  const [geoForm, setGeoForm] = useState({ name: '', description: '', category: 'restricted_zone' });

  const refresh = async () => {
    try {
      const [g, v, a, h] = await Promise.all([
        api('/geofences'),
        api('/vehicles'),
        api('/alerts'),
        api('/violations/history?limit=50'),
      ]);
      setGeofences(g.geofences || []);
      setVehicles(v.vehicles || []);
      setAlerts(a.alerts || []);
      setHistory(h.violations || []);
    } catch (e) {
      setToast({ type: 'error', text: e.message });
    }
  };

  useEffect(() => {
    refresh();
  }, []);

  const visibleGeofences = useMemo(
    () => (categoryFilter ? geofences.filter((g) => g.category === categoryFilter) : geofences),
    [geofences, categoryFilter]
  );

  useEffect(() => {
    const es = new EventSource(API + '/ws/alerts');
    es.onmessage = (e) => {
      const x = JSON.parse(e.data);
      setLive((p) => [x, ...p].slice(0, 8));
      setHighlightId(x.geofence?.geofence_id || null);
      setToast({
        type: 'success',
        text: `${x.event_type.toUpperCase()}: ${x.vehicle.vehicle_number} ${x.event_type === 'entry' ? 'entered' : 'left'} ${x.geofence.geofence_name}`,
      });
      refresh();
      setTimeout(() => setHighlightId(null), 4000);
    };
    es.onerror = () => {};
    return () => es.close();
  }, []);

  useEffect(() => {
    if (!toast) return;
    const t = setTimeout(() => setToast(null), 5000);
    return () => clearTimeout(t);
  }, [toast]);

  useEffect(() => {
    if (vehicles.length && !locateVehicle) setLocateVehicle(vehicles[0].id);
  }, [vehicles, locateVehicle]);

  const stats = useMemo(
    () => ({
      zones: geofences.length,
      vehicles: vehicles.length,
      events: history.length,
      restricted: geofences.filter((x) => x.category === 'restricted_zone').length,
    }),
    [geofences, vehicles, history]
  );

  // Prefer vehicle-specific alert rules; else global rules; else geofence containing last location.
  const vehicleFocusIds = useMemo(() => {
    if (!locateVehicle) return [];
    const specific = alerts.filter((a) => a.vehicle_id === locateVehicle).map((a) => a.geofence_id);
    if (specific.length) return [...new Set(specific)];
    const global = alerts.filter((a) => !a.vehicle_id).map((a) => a.geofence_id);
    if (global.length) return [...new Set(global)];
    const veh = vehicles.find((v) => v.id === locateVehicle);
    const loc = veh?.current_location;
    if (!loc) return [];
    // fallback: any zone whose bbox contains the vehicle (rough, good enough for camera focus)
    return geofences
      .filter((g) => {
        const coords = g.coordinates || [];
        if (coords.length < 3) return false;
        const lats = coords.map((c) => c[0]);
        const lngs = coords.map((c) => c[1]);
        return (
          loc.latitude >= Math.min(...lats) &&
          loc.latitude <= Math.max(...lats) &&
          loc.longitude >= Math.min(...lngs) &&
          loc.longitude <= Math.max(...lngs)
        );
      })
      .map((g) => g.id);
  }, [alerts, locateVehicle, vehicles, geofences]);

  const focusLabel = useMemo(() => {
    if (!locateVehicle) return '';
    const zones = geofences.filter((g) => vehicleFocusIds.includes(g.id));
    if (zones.length) return zones.map((g) => g.name).join(', ');
    const veh = vehicles.find((v) => v.id === locateVehicle);
    if (veh?.current_location) return 'No linked fence — map will show vehicle location only';
    return 'No Alert Rule / location yet — add an Alert Rule to auto-focus a fence';
  }, [locateVehicle, vehicleFocusIds, geofences, vehicles]);

  const submit = async (fn, ok = 'Saved successfully') => {
    setBusy(true);
    try {
      await fn();
      await refresh();
      setToast({ type: 'success', text: ok });
    } catch (e) {
      setToast({ type: 'error', text: e.message });
    } finally {
      setBusy(false);
    }
  };

  const mapMode = tab === 'geofences' && drawing ? 'draw' : tab === 'vehicles' ? 'locate' : 'view';

  const onMapClick = (lat, lng) => {
    if (mapMode === 'draw') {
      setDraftPoints((p) => [...p, [Number(lat.toFixed(6)), Number(lng.toFixed(6))]]);
      return;
    }
    if (mapMode === 'locate') {
      setClickCoords({ latitude: Number(lat.toFixed(6)), longitude: Number(lng.toFixed(6)) });
    }
  };

  const saveDrawnGeofence = () =>
    submit(async () => {
      const coordinates = closePolygon(draftPoints);
      await api('/geofences', {
        method: 'POST',
        body: JSON.stringify({ ...geoForm, coordinates }),
      });
      setDraftPoints([]);
      setDrawing(false);
      setGeoForm({ name: '', description: '', category: 'restricted_zone' });
    }, 'Geofence created from map');

  const pushLocation = async (latitude, longitude) => {
    setBusy(true);
    try {
      if (!locateVehicle) throw new Error('Select a vehicle first');
      const res = await api('/vehicles/location', {
        method: 'POST',
        body: JSON.stringify({
          vehicle_id: locateVehicle,
          latitude,
          longitude,
          timestamp: new Date().toISOString(),
        }),
      });
      await refresh();
      const inside = res.current_geofences || [];
      if (inside.length) {
        setToast({
          type: 'success',
          text: `Location saved INSIDE: ${inside.map((g) => g.geofence_name).join(', ')}. Watch Overview for ENTRY if this was a new enter.`,
        });
        setHighlightId(inside[0].geofence_id);
      } else {
        setToast({
          type: 'error',
          text: 'Location saved OUTSIDE all geofences. Click clearly inside the colored polygon, or send an outside→inside pair for ENTRY.',
        });
      }
      setTab('overview');
    } catch (e) {
      setToast({ type: 'error', text: e.message });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="shell">
      <header>
        <div>
          <div className="eyebrow">REAL-TIME OPERATIONS</div>
          <h1>
            Geo<span>Sentinel</span>
          </h1>
          <p className="sub">Interactive geofencing command center</p>
        </div>
        <div className="connection">
          <i /> LIVE MONITORING
          <div className="api">{API.replace(/^https?:\/\//, '')}</div>
        </div>
      </header>

      <nav>
        {[
          ['overview', 'Overview'],
          ['geofences', 'Geofences'],
          ['vehicles', 'Vehicles'],
          ['rules', 'Alert Rules'],
          ['history', 'Violation History'],
        ].map(([id, label]) => (
          <button className={tab === id ? 'active' : ''} onClick={() => setTab(id)} key={id}>
            {label}
          </button>
        ))}
      </nav>

      {toast && (
        <div className={'toast ' + toast.type}>
          <b>{toast.type === 'success' ? '✓' : '!'}</b>
          {toast.text}
        </div>
      )}

      {tab === 'overview' && (
        <>
          <div className="stats">
            <Stat n={stats.zones} label="Active zones" icon="⌁" />
            <Stat n={stats.vehicles} label="Tracked vehicles" icon="▣" />
            <Stat n={stats.events} label="Events recorded" icon="◌" />
            <Stat n={stats.restricted} label="Restricted zones" icon="!" danger />
          </div>
          <div className="grid-main">
            <Card title="Live coverage map" accent="map-card">
              <MapBoard geofences={geofences} vehicles={vehicles} highlightId={highlightId} mode="view" height={380} />
              <div className="legend">
                <span>
                  <b className="dot zone" />
                  Geofence
                </span>
                <span>
                  <b className="dot vehicle" />
                  Vehicle
                </span>
                <span>
                  <b className="dot restricted" />
                  Restricted
                </span>
              </div>
            </Card>
            <Card title="Incoming alerts" accent="alerts-card">
              <Alerts items={live} />
              {live.length === 0 && <Empty text="No live events yet. Click the map on Vehicles to move a unit into a zone." />}
            </Card>
          </div>
          <div className="grid-two">
            <Card title="Registered fleet">
              <Fleet vehicles={vehicles} />
            </Card>
            <Card title="Configured rules">
              <Rules items={alerts} geofences={geofences} />
            </Card>
          </div>
        </>
      )}

      {tab === 'geofences' && (
        <div className="grid-main map-first">
          <Card
            title="Draw geofence on map"
            accent="map-card"
            action={
              <div className="map-actions">
                <button
                  type="button"
                  className={drawing ? 'chip active' : 'chip'}
                  onClick={() => {
                    setDrawing((d) => !d);
                    setDraftPoints([]);
                  }}
                >
                  {drawing ? 'Drawing…' : 'Start draw'}
                </button>
                <button type="button" className="chip" onClick={() => setDraftPoints((p) => p.slice(0, -1))} disabled={!draftPoints.length}>
                  Undo
                </button>
                <button type="button" className="chip" onClick={() => setDraftPoints([])} disabled={!draftPoints.length}>
                  Clear
                </button>
              </div>
            }
          >
            <p className="hint">
              {drawing
                ? `Click the map to place vertices (${draftPoints.length} points). Need ≥3, then save below.`
                : 'Turn on Start draw, click vertices around a zone, then fill the form and save.'}
            </p>
            <MapBoard
              geofences={geofences}
              vehicles={vehicles}
              mode={drawing ? 'draw' : 'view'}
              draftPoints={draftPoints}
              onMapClick={onMapClick}
              height={420}
            />
          </Card>
          <div className="stack">
            <Card title="Zone details">
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  saveDrawnGeofence();
                }}
              >
                <Input label="Zone name" value={geoForm.name} onChange={(v) => setGeoForm({ ...geoForm, name: v })} placeholder="Central restricted zone" />
                <Input label="Description" value={geoForm.description} onChange={(v) => setGeoForm({ ...geoForm, description: v })} required={false} placeholder="Purpose of this zone" />
                <label>
                  <span>Category</span>
                  <select value={geoForm.category} onChange={(e) => setGeoForm({ ...geoForm, category: e.target.value })}>
                    {categories.map((x) => (
                      <option key={x}>{x}</option>
                    ))}
                  </select>
                </label>
                <div className="coords-preview">
                  <span>Drawn coordinates</span>
                  <code>{draftPoints.length ? JSON.stringify(draftPoints) : 'None yet — draw on the map'}</code>
                </div>
                <button className="primary" disabled={busy || draftPoints.length < 3}>
                  {busy ? 'Saving…' : 'Save geofence'}
                </button>
              </form>
            </Card>
            <Card title="Zones">
              <div className="filter-row">
                <select value={categoryFilter} onChange={(e) => setCategoryFilter(e.target.value)}>
                  <option value="">All categories</option>
                  {categories.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </select>
                <span className="muted">{visibleGeofences.length} zones</span>
              </div>
              <div className="list">
                {visibleGeofences.map((g) => (
                  <div className="row" key={g.id}>
                    <div className="badge">{g.category.slice(0, 2).toUpperCase()}</div>
                    <div>
                      <b>{g.name}</b>
                      <small>{g.description || 'No description'}</small>
                    </div>
                    <em className={g.category === 'restricted_zone' ? 'red' : ''}>{g.category.replace('_', ' ')}</em>
                  </div>
                ))}
                {visibleGeofences.length === 0 && <Empty text="No geofences yet." />}
              </div>
            </Card>
          </div>
        </div>
      )}

      {tab === 'vehicles' && (
        <div className="grid-main map-first">
          <Card title="Click map to set vehicle location" accent="map-card">
            <p className="hint">
              Select a vehicle — the map zooms to its alert-linked geofence(s). Click <b>inside</b> the highlighted polygon for ENTRY, outside for EXIT.
            </p>
            {locateVehicle && (
              <div className="focus-banner">
                Focusing: <b>{vehicles.find((v) => v.id === locateVehicle)?.vehicle_number || 'vehicle'}</b>
                <span className="muted"> · {focusLabel}</span>
              </div>
            )}
            <MapBoard
              key={`locate-${locateVehicle}-${vehicleFocusIds.join(',')}`}
              geofences={geofences}
              vehicles={vehicles}
              mode="locate"
              selectedVehicleId={locateVehicle}
              focusGeofenceIds={vehicleFocusIds}
              highlightId={vehicleFocusIds[0] || highlightId}
              onMapClick={onMapClick}
              height={420}
            />
          </Card>
          <div className="stack">
            <CreateVehicle onSubmit={(x) => submit(async () => api('/vehicles', { method: 'POST', body: JSON.stringify(x) }))} busy={busy} />
            <Card title="Fleet tracking">
              <Fleet
                vehicles={vehicles}
                detailed
                selectedId={locateVehicle}
                onSelect={(id) => setLocateVehicle(id)}
              />
              <div className="location-box">
                <h3>Push location update</h3>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    const x = Object.fromEntries(new FormData(e.currentTarget));
                    pushLocation(Number(x.latitude), Number(x.longitude));
                  }}
                >
                  <label>
                    <span>Vehicle</span>
                    <select name="vehicle_id" value={locateVehicle} onChange={(e) => setLocateVehicle(e.target.value)} required>
                      {vehicles.map((v) => (
                        <option key={v.id} value={v.id}>
                          {v.vehicle_number}
                        </option>
                      ))}
                    </select>
                  </label>
                  <div className="form-row">
                    <Input
                      label="Latitude"
                      name="latitude"
                      type="number"
                      step="any"
                      value={clickCoords?.latitude ?? ''}
                      onChange={(v) => setClickCoords((c) => ({ latitude: Number(v), longitude: c?.longitude ?? '' }))}
                      placeholder="28.617"
                    />
                    <Input
                      label="Longitude"
                      name="longitude"
                      type="number"
                      step="any"
                      value={clickCoords?.longitude ?? ''}
                      onChange={(v) => setClickCoords((c) => ({ latitude: c?.latitude ?? '', longitude: Number(v) }))}
                      placeholder="77.215"
                    />
                  </div>
                  <button className="primary" disabled={busy || !vehicles.length}>
                    Send location
                  </button>
                  {clickCoords && (
                    <button
                      type="button"
                      className="secondary"
                      disabled={busy}
                      onClick={() => pushLocation(clickCoords.latitude, clickCoords.longitude)}
                    >
                      Send map click now
                    </button>
                  )}
                </form>
              </div>
            </Card>
          </div>
        </div>
      )}

      {tab === 'rules' && (
        <div className="grid-two">
          <CreateRule
            vehicles={vehicles}
            geofences={geofences}
            onSubmit={(x) => submit(async () => api('/alerts/configure', { method: 'POST', body: JSON.stringify(x) }))}
            busy={busy}
          />
          <Card title="Active alert rules">
            <Rules items={alerts} geofences={geofences} detailed />
          </Card>
        </div>
      )}

      {tab === 'history' && (
        <History
          history={history}
          vehicles={vehicles}
          geofences={geofences}
          onFilter={async (q) => {
            try {
              const x = await api('/violations/history?' + new URLSearchParams(q));
              setHistory(x.violations || []);
            } catch (e) {
              setToast({ type: 'error', text: e.message });
            }
          }}
        />
      )}

      <footer>
        <span>GeoSentinel · Assessment build</span>
        <span>Leaflet map · SSE alerts · time_ns on every response</span>
      </footer>
    </div>
  );
}

function Stat({ n, label, icon, danger }) {
  return (
    <div className="stat">
      <div className={'stat-icon ' + (danger ? 'danger' : '')}>{icon}</div>
      <div>
        <strong>{n}</strong>
        <span>{label}</span>
      </div>
    </div>
  );
}
function Empty({ text }) {
  return <div className="empty">{text}</div>;
}
function Alerts({ items }) {
  return (
    <div className="list alerts">
      {items.map((x, i) => (
        <div className="alert" key={x.event_id || i}>
          <div className={'event-icon ' + x.event_type}>{x.event_type === 'entry' ? '↗' : '↙'}</div>
          <div>
            <b>
              {x.vehicle.vehicle_number} <span className="muted">· {x.geofence.geofence_name}</span>
            </b>
            <small>
              {x.event_type.toUpperCase()} · {new Date(x.timestamp).toLocaleString()}
            </small>
          </div>
          <em>{x.geofence.category.replace('_', ' ')}</em>
        </div>
      ))}
    </div>
  );
}
function Fleet({ vehicles, detailed, selectedId, onSelect }) {
  return (
    <div className="list">
      {vehicles.map((v) => (
        <div
          className={'row' + (selectedId === v.id ? ' selected' : '') + (onSelect ? ' clickable' : '')}
          key={v.id}
          onClick={() => onSelect?.(v.id)}
        >
          <div className="vehicle-avatar">{v.vehicle_type?.slice(0, 1).toUpperCase()}</div>
          <div>
            <b>{v.vehicle_number}</b>
            <small>
              {v.driver_name} · {v.vehicle_type}
              {v.current_location ? ` · ${v.current_location.latitude.toFixed(3)}, ${v.current_location.longitude.toFixed(3)}` : ''}
            </small>
          </div>
          {detailed && <em className={v.current_location ? 'green' : ''}>{v.current_location ? 'TRACKING' : 'NO SIGNAL'}</em>}
        </div>
      ))}
      {vehicles.length === 0 && <Empty text="Register a vehicle to see it here." />}
    </div>
  );
}
function Rules({ items, geofences, detailed }) {
  return (
    <div className="list">
      {items.map((a) => (
        <div className="row" key={a.alert_id}>
          <div className="rule-icon">⌁</div>
          <div>
            <b>{a.geofence_name || geofences.find((g) => g.id === a.geofence_id)?.name || a.geofence_id}</b>
            <small>
              {a.vehicle_number || 'All vehicles'} · {a.event_type}
            </small>
          </div>
          {detailed && <em className="green">ACTIVE</em>}
        </div>
      ))}
      {items.length === 0 && <Empty text="No alert rules configured." />}
    </div>
  );
}
function Form({ title, children, onSubmit, busy }) {
  return (
    <Card title={title}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          onSubmit(Object.fromEntries(new FormData(e.currentTarget)));
        }}
      >
        {children}
        <button className="primary" disabled={busy}>
          {busy ? 'Saving…' : 'Save record'}
        </button>
      </form>
    </Card>
  );
}
function Input({ label, name, type = 'text', required = true, placeholder = '', step, value, onChange }) {
  const controlled = value !== undefined;
  return (
    <label>
      <span>{label}</span>
      <input
        name={name}
        type={type}
        required={required}
        placeholder={placeholder}
        step={step}
        {...(controlled ? { value: value === '' || value === undefined || Number.isNaN(value) ? '' : value, onChange: (e) => onChange?.(e.target.value) } : {})}
      />
    </label>
  );
}
function CreateVehicle({ onSubmit, busy }) {
  return (
    <Form title="Register vehicle" onSubmit={onSubmit} busy={busy}>
      <Input label="Vehicle number" name="vehicle_number" placeholder="DL-01-AB-1234" />
      <Input label="Driver name" name="driver_name" placeholder="Assigned driver" />
      <Input label="Vehicle type" name="vehicle_type" placeholder="truck / van / car" />
      <Input label="Phone" name="phone" placeholder="+91 98765 43210" />
    </Form>
  );
}
function CreateRule({ vehicles, geofences, onSubmit, busy }) {
  return (
    <Form title="Configure alert rule" onSubmit={onSubmit} busy={busy}>
      <label>
        <span>Geofence</span>
        <select name="geofence_id" required defaultValue="">
          <option value="" disabled>
            {geofences.length ? 'Select a geofence' : 'No geofences yet — create one first'}
          </option>
          {geofences.map((g) => (
            <option key={g.id} value={g.id}>
              {g.name} ({g.category.replace('_', ' ')})
            </option>
          ))}
        </select>
      </label>
      <label>
        <span>
          Vehicle <small>(optional)</small>
        </span>
        <select name="vehicle_id">
          <option value="">All vehicles</option>
          {vehicles.map((v) => (
            <option key={v.id} value={v.id}>
              {v.vehicle_number}
            </option>
          ))}
        </select>
      </label>
      <label>
        <span>Event type</span>
        <select name="event_type" defaultValue="both">
          <option>both</option>
          <option>entry</option>
          <option>exit</option>
        </select>
      </label>
    </Form>
  );
}
function History({ history, vehicles, geofences, onFilter }) {
  const [page, setPage] = useState(0);
  const [vehicleId, setVehicleId] = useState('');
  const [geofenceId, setGeofenceId] = useState('');
  const [startDate, setStartDate] = useState('');
  const [endDate, setEndDate] = useState('');
  const limit = 20;

  const apply = (next = {}) => {
    const v = next.vehicle_id ?? vehicleId;
    const g = next.geofence_id ?? geofenceId;
    const s = next.start_date ?? startDate;
    const e = next.end_date ?? endDate;
    const p = next.page ?? page;
    const q = { limit: String(limit), offset: String(p * limit) };
    if (v) q.vehicle_id = v;
    if (g) q.geofence_id = g;
    if (s) q.start_date = new Date(s).toISOString();
    if (e) q.end_date = new Date(e).toISOString();
    onFilter(q);
  };

  return (
    <Card title="Violation history">
      <div className="filters wrap">
        <select
          value={vehicleId}
          onChange={(e) => {
            setVehicleId(e.target.value);
            setPage(0);
            apply({ vehicle_id: e.target.value, page: 0 });
          }}
        >
          <option value="">All vehicles</option>
          {vehicles.map((v) => (
            <option value={v.id} key={v.id}>
              {v.vehicle_number}
            </option>
          ))}
        </select>
        <select
          value={geofenceId}
          onChange={(e) => {
            setGeofenceId(e.target.value);
            setPage(0);
            apply({ geofence_id: e.target.value, page: 0 });
          }}
        >
          <option value="">All geofences</option>
          {geofences.map((g) => (
            <option value={g.id} key={g.id}>
              {g.name}
            </option>
          ))}
        </select>
        <input
          type="datetime-local"
          value={startDate}
          onChange={(e) => {
            setStartDate(e.target.value);
            setPage(0);
            apply({ start_date: e.target.value, page: 0 });
          }}
        />
        <input
          type="datetime-local"
          value={endDate}
          onChange={(e) => {
            setEndDate(e.target.value);
            setPage(0);
            apply({ end_date: e.target.value, page: 0 });
          }}
        />
      </div>
      <div className="table">
        <div className="tr th">
          <span>EVENT</span>
          <span>VEHICLE</span>
          <span>GEOFENCE</span>
          <span>LOCATION / TIME</span>
        </div>
        {history.map((v) => (
          <div className="tr" key={v.id}>
            <span>
              <i className={v.event_type} />
              {v.event_type}
            </span>
            <span>{v.vehicle_number}</span>
            <span>{v.geofence_name}</span>
            <span>
              {v.latitude.toFixed(4)}, {v.longitude.toFixed(4)}
              <small>{new Date(v.timestamp).toLocaleString()}</small>
            </span>
          </div>
        ))}
        {history.length === 0 && <Empty text="No violations match the current filters." />}
      </div>
      <div className="pager">
        <button
          type="button"
          className="chip"
          disabled={page === 0}
          onClick={() => {
            const p = page - 1;
            setPage(p);
            apply({ page: p });
          }}
        >
          Prev
        </button>
        <span className="muted">Page {page + 1}</span>
        <button
          type="button"
          className="chip"
          disabled={history.length < limit}
          onClick={() => {
            const p = page + 1;
            setPage(p);
            apply({ page: p });
          }}
        >
          Next
        </button>
      </div>
    </Card>
  );
}

createRoot(document.getElementById('root')).render(<App />);
