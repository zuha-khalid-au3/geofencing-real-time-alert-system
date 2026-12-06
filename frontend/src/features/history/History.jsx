import React, { useState } from 'react';
import Card from '../../components/Card.jsx';
import Empty from '../../components/Empty.jsx';

export default function History({ history, vehicles, geofences, onFilter }) {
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
