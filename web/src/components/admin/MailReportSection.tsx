import { Mail } from "lucide-react";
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
    <Section icon={<Mail size={15} />} title={t("title")} side={report?.configured ? t("days", { n: report.days }) : undefined}>
      <div className="px-4 pt-3 text-[0.88rem] leading-relaxed">
        {!report ? <p className="text-muted">{t("unavailable")}</p> : !report.configured ? <p className="text-muted">{t("notConfigured")}</p> : (
          <>
            <p>
              {t("sent", { n: report.sent })}
              <span className={report.failed > 0 ? "font-semibold text-warn" : ""}>{t("failed", { n: report.failed })}</span>
            </p>
            <p className="text-[0.74rem] text-muted">{report.lastSentAt ? t("lastSent", { when: timeAgo(report.lastSentAt, locale) }) : t("neverSent")}</p>
          </>
        )}
      </div>
      {report && report.recentFailures.length > 0 && (
        <ul className="pt-2">
          {report.recentFailures.map((f, i) => (
            <li key={i} className="mx-2 flex min-h-11 items-center gap-3 border-b border-line-2 py-2 pl-2 pr-1 text-[0.84rem]">
              <span className="min-w-0 flex-1">{t(letterKey(f.letter))}<span className="block text-[0.74rem] text-warn">{t(causeKey(f.cause))}</span></span>
              <span className="shrink-0 text-[0.74rem] text-muted">{timeAgo(f.at, locale)}</span>
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}
