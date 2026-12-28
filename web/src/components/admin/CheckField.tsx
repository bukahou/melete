import { useId } from "react";

/** 一个勾选项：一句话，下面补一句勾了会怎样。 */
export function CheckField({ label, tip, ...input }: { label: string; tip: string } & Pick<React.ComponentProps<"input">, "name" | "checked" | "onChange" | "disabled">) {
  const id = useId();
  return (
    <div className="flex items-start gap-2.5 text-[0.88rem]">
      <input {...input} id={id} type="checkbox" value="yes" aria-describedby={`${id}-tip`} className="mt-1 size-[1.05rem] shrink-0 accent-[var(--color-accent)]" />
      <span className="min-w-0">
        <label htmlFor={id} className="block">{label}</label>
        <span id={`${id}-tip`} className="mt-0.5 block text-[0.78rem] leading-relaxed text-muted">{tip}</span>
      </span>
    </div>
  );
}
