/**
 * 「我的」的版面：一组一组往下排，电脑上组名在左、内容在右，手机上组名在上。组里一行一项，用细线分开。
 */
export function SettingGroup({ id, title, side, children }: { id?: string; title: React.ReactNode; side?: React.ReactNode; children: React.ReactNode }) {
  return (
    <section id={id} className="setting-group">
      <h2>{title}{side && <small className="num">{side}</small>}</h2>
      <div>{children}</div>
    </section>
  );
}

/**
 * 一行：是什么、现在是什么（下面可以补一句小字）、右边能做什么。
 * labelId 给右边的按钮用：几个按钮字一样时，读屏要连这一行的名字一起念。
 */
export function SettingRow({ label, labelId, value, note, children }: {
  label?: React.ReactNode; labelId?: string; value?: React.ReactNode; note?: React.ReactNode; children?: React.ReactNode;
}) {
  return (
    <li className="setting-row">
      {label && <span id={labelId} className="setting-label">{label}</span>}
      <span className="setting-value">{value}{note && <small>{note}</small>}</span>
      {children}
    </li>
  );
}
