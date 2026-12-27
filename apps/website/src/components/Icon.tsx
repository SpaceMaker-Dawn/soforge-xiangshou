export type IconName =
  | "check"
  | "x"
  | "escort"
  | "bed"
  | "car"
  | "bowl"
  | "shield"
  | "pin"
  | "camera"
  | "doc"
  | "lock"
  | "chev-r"
  | "phone"
  | "clock";

export function Icon({ name, className = "ico" }: { name: IconName; className?: string }) {
  return (
    <svg className={className} aria-hidden="true">
      <use href={`#i-${name}`} />
    </svg>
  );
}
