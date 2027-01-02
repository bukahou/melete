import { getLocale, getTranslations } from "next-intl/server";
import { getMailReport, type MailReport } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { causeKey, letterKey } from "@/lib/mailReport";
import { unstable_rethrow } from "next/navigation";
import { Section } from "@/components/Page";

/** 最近寄信好不好。信在回答之后才寄，没寄出去时页面上照样说「已发送」，只有这里看得到。取不到时不影响这一页别的内容。 */
export async function MailReportSection() {
  const [t, locale] = await Promise.all([getTranslations("admin.mail"), getLocale()]);
  let report: MailReport | null = null;
  try {
    report = await getMailReport();
  } catch (e) {
    unstable_rethrow(e);
  }
  return (
    <Section title={t("title")} side={report?.configured ? t("days", { n: report.days }) : undefined}>
      <div>
        {!report ? <p className="text-muted">{t("unavailable")}</p> : !report.configured ? <p className="text-muted">{t("notConfigured")}</p> : (
          <>
            <p>
              {t("sent", { n: report.sent })}
              <span className={report.failed > 0 ? "font-semibold text-warn" : ""}>{t("failed", { n: report.failed })}</span>
            </p>
            <p className="text-[0.8125rem] text-muted">{report.lastSentAt ? t("lastSent", { when: timeAgo(report.lastSentAt, locale) }) : t("neverSent")}</p>
          </>
        )}
      </div>
      {report && report.recentFailures.length > 0 && (
        <ul className="mt-3">
          {report.recentFailures.map((f, i) => (
            <li key={i} className="setting-row">
              <span className="setting-value">{t(letterKey(f.letter))}<small className="text-warn!">{t(causeKey(f.cause))}</small></span>
              <span className="shrink-0 text-[0.8125rem] text-muted">{timeAgo(f.at, locale)}</span>
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}
