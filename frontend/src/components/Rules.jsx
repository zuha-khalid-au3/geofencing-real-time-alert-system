import Empty from './Empty.jsx';

export default function Rules({ items, geofences, detailed }) {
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
