import Form from '../../components/Form.jsx';

export default function CreateRule({ vehicles, geofences, onSubmit, busy }) {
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
