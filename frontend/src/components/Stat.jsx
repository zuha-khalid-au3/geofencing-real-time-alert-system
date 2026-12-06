export default function Stat({ n, label, icon, danger }) {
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
