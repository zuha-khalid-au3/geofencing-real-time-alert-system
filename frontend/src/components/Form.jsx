import Card from './Card.jsx';

export default function Form({ title, children, onSubmit, busy }) {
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
