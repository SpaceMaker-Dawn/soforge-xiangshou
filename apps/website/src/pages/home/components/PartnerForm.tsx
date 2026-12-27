import { useRef, useState, type FormEvent } from "react";
import { SoButton, SoField, SoInput, SoSelect, SoTextarea } from "soforge-design";
import { Icon } from "../../../components/Icon";
import { PARTNER } from "../../../content/site";

interface PartnerFormValues {
  type: string;
  name: string;
  contact: string;
  phone: string;
  note: string;
}

type ValidatedField = "name" | "contact" | "phone";
type FieldErrors = Partial<Record<ValidatedField, string>>;

interface SubmittedApplication {
  name: string;
  type: string;
  contact: string;
}

const PHONE_PATTERN = /^[0-9+\-\s]{7,20}$/;

const INITIAL_VALUES: PartnerFormValues = {
  type: PARTNER.form.typeOptions[0],
  name: "",
  contact: "",
  phone: "",
  note: "",
};

const TYPE_OPTIONS = PARTNER.form.typeOptions.map((label) => ({ label, value: label }));

function validate(values: PartnerFormValues): { errors: FieldErrors; first?: ValidatedField } {
  const errors: FieldErrors = {};
  if (!values.name.trim()) errors.name = PARTNER.form.errors.name;
  if (!values.contact.trim()) errors.contact = PARTNER.form.errors.contact;
  if (!PHONE_PATTERN.test(values.phone.trim())) errors.phone = PARTNER.form.errors.phone;
  const order: ValidatedField[] = ["name", "contact", "phone"];
  return { errors, first: order.find((field) => errors[field]) };
}

/**
 * 合作申请表单（第一版）：前端校验 + 占位提交，不调用后端接口、不新增表；
 * 后端合作申请接口上线后在此接入提交。
 */
export function PartnerForm() {
  const [values, setValues] = useState<PartnerFormValues>(INITIAL_VALUES);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [submitted, setSubmitted] = useState<SubmittedApplication | null>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const contactRef = useRef<HTMLInputElement>(null);
  const phoneRef = useRef<HTMLInputElement>(null);

  const formError = errors.name ?? errors.contact ?? errors.phone ?? "";

  function update<K extends keyof PartnerFormValues>(key: K, value: PartnerFormValues[K]) {
    setValues((prev) => ({ ...prev, [key]: value }));
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { errors: next, first } = validate(values);
    setErrors(next);
    if (first) {
      const refs: Record<ValidatedField, typeof nameRef> = { name: nameRef, contact: contactRef, phone: phoneRef };
      refs[first].current?.focus();
      return;
    }
    setSubmitted({ name: values.name.trim(), type: values.type, contact: values.contact.trim() });
  }

  function handleReset() {
    setValues(INITIAL_VALUES);
    setErrors({});
    setSubmitted(null);
  }

  if (submitted) {
    return (
      <div className="partner-form">
        <div className="partner-ok" role="status">
          <span className="ok-ic">
            <Icon name="check" />
          </span>
          <h3>{PARTNER.form.successTitle}</h3>
          <p>
            已收到「{submitted.name}」的{submitted.type}合作申请。县站合作负责人会在 2 个工作日内联系 {submitted.contact}，沟通资质材料与准入流程。
          </p>
          <SoButton className="btn btn-ghost btn-sm" onClick={handleReset}>
            {PARTNER.form.reset}
          </SoButton>
        </div>
      </div>
    );
  }

  return (
    <div className="partner-form">
      <form onSubmit={handleSubmit} noValidate>
        <div className="form-row">
          <SoField label={PARTNER.form.typeLabel} htmlFor="partner-type" className="partner-field">
            <SoSelect
              id="partner-type"
              options={TYPE_OPTIONS}
              value={values.type}
              onValueChange={(next) => update("type", String(next ?? TYPE_OPTIONS[0].value))}
            />
          </SoField>
          <SoField label={PARTNER.form.nameLabel} htmlFor="partner-name" className="partner-field">
            <SoInput
              id="partner-name"
              ref={nameRef}
              value={values.name}
              onValueChange={(next) => update("name", next)}
              placeholder={PARTNER.form.namePlaceholder}
              autoComplete="organization"
              invalid={Boolean(errors.name)}
            />
          </SoField>
        </div>
        <div className="form-row form-row-gap">
          <SoField label={PARTNER.form.contactLabel} htmlFor="partner-contact" className="partner-field">
            <SoInput
              id="partner-contact"
              ref={contactRef}
              value={values.contact}
              onValueChange={(next) => update("contact", next)}
              placeholder={PARTNER.form.contactPlaceholder}
              autoComplete="name"
              invalid={Boolean(errors.contact)}
            />
          </SoField>
          <SoField label={PARTNER.form.phoneLabel} htmlFor="partner-phone" className="partner-field">
            <SoInput
              id="partner-phone"
              ref={phoneRef}
              value={values.phone}
              onValueChange={(next) => update("phone", next)}
              placeholder={PARTNER.form.phonePlaceholder}
              autoComplete="tel"
              inputMode="tel"
              invalid={Boolean(errors.phone)}
            />
          </SoField>
        </div>
        <SoField label={PARTNER.form.noteLabel} htmlFor="partner-note" className="partner-field partner-field-single">
          <SoTextarea
            id="partner-note"
            value={values.note}
            onValueChange={(next) => update("note", next)}
            placeholder={PARTNER.form.notePlaceholder}
            rows={3}
          />
        </SoField>
        <div className="form-msg" role="alert">
          {formError}
        </div>
        <SoButton type="submit" className="btn btn-primary btn-block btn-lg partner-submit">
          {PARTNER.form.submit}
        </SoButton>
        <p className="sub-sm partner-consent">{PARTNER.form.consent}</p>
      </form>
    </div>
  );
}
