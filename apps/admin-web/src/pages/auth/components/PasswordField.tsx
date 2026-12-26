import { SoField, SoInput } from "soforge-design";

interface Props {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  placeholder?: string;
  autoComplete?: string;
  autoFocus?: boolean;
}

export function PasswordField({ id, label, value, onChange, error, placeholder, autoComplete, autoFocus }: Props) {
  return (
    <SoField label={label} htmlFor={id} error={error} required>
      <SoInput
        id={id}
        type="password"
        value={value}
        onValueChange={onChange}
        placeholder={placeholder}
        autoComplete={autoComplete}
        invalid={Boolean(error)}
        autoFocus={autoFocus}
      />
    </SoField>
  );
}
