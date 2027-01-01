import { useId } from "react";

/** 几选一里的一项：一句话，下面补一句选了会怎样。 */
export function ChoiceField({ label, tip, ...input }: { label: string; tip: string } & Pick<React.ComponentProps<"input">, "name" | "value" | "defaultChecked" | "disabled">) {
  const id = useId();
  return (
    <div className={`flex items-start gap-2.5 text-[0.88rem] ${input.disabled ? "text-muted" : ""}`}>
      <input {...input} id={id} type="radio" aria-describedby={`${id}-tip`} className="mt-1 size-[1.05rem] shrink-0 accent-[var(--color-accent)]" />
      <span className="min-w-0">
        <label htmlFor={id} className="block">{label}</label>
        <span id={`${id}-tip`} className="mt-0.5 block text-[0.78rem] leading-relaxed text-muted">{tip}</span>
      </span>
    </div>
  );
}
