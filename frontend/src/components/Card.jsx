export default function Card({ title, children, accent = '', action }) {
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
