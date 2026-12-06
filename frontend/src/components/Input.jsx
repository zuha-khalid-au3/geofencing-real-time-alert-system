export default function Input({ label, name, type = 'text', required = true, placeholder = '', step, value, onChange }) {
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
        {...(controlled
          ? {
              value: value === '' || value === undefined || Number.isNaN(value) ? '' : value,
              onChange: (e) => onChange?.(e.target.value),
            }
          : {})}
      />
    </label>
  );
}
