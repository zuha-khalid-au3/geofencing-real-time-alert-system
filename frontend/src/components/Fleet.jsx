import Empty from './Empty.jsx';

export default function Fleet({ vehicles, detailed, selectedId, onSelect }) {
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
