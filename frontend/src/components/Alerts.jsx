export default function Alerts({ items }) {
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
