import Form from '../../components/Form.jsx';
import Input from '../../components/Input.jsx';

export default function CreateVehicle({ onSubmit, busy }) {
  return (
    <Form title="Register vehicle" onSubmit={onSubmit} busy={busy}>
      <Input label="Vehicle number" name="vehicle_number" placeholder="DL-01-AB-1234" />
      <Input label="Driver name" name="driver_name" placeholder="Assigned driver" />
      <Input label="Vehicle type" name="vehicle_type" placeholder="truck / van / car" />
      <Input label="Phone" name="phone" placeholder="+91 98765 43210" />
    </Form>
  );
}
