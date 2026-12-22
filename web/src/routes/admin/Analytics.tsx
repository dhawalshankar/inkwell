import { Link, useSearchParams } from "react-router";
import { analyticsRanges, otherPaths, useAnalytics, type Analytics as AnalyticsData, type AnalyticsRange } from "../../api/adminAnalytics";
import { de } from "../../i18n/de";
import { formatDayRange } from "../../lib/format";
import { Card, CardBody, CardHeader, CardTitle, EmptyState, Query, Select, Skeleton, StatTile, Table, TD, TH, TR } from "../../ui";

const t = de.admin.analytics;

const pct = new Intl.NumberFormat("de-DE", { style: "percent", maximumFractionDigits: 1 });
const day = (d: string) => formatDayRange(d, null) ?? d;

// useRange is the range in ?tage=, 30 days without one.
function useRange(): [AnalyticsRange, (days: AnalyticsRange) => void] {
  const [params, setParams] = useSearchParams();
  const v = Number(params.get("tage"));
  const range = analyticsRanges.find((r) => r === v) ?? 30;
  const set = (days: AnalyticsRange) => {
    const next = new URLSearchParams(params);
    if (days === 30) next.delete("tage");
    else next.set("tage", String(days));
    setParams(next, { replace: true });
  };
  return [range, set];
}

export default function Analytics() {
  const [range, setRange] = useRange();
  const query = useAnalytics(range);
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <div>
        <Select
          label={t.rangeLabel}
          value={String(range)}
          onValueChange={(v) => setRange(Number(v) as AnalyticsRange)}
          options={analyticsRanges.map((r) => ({ value: String(r), label: t.range(r) }))}
        />
      </div>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (data.total === 0 ? <EmptyState title={t.none} /> : <Report data={data} />)}
      </Query>
    </div>
  );
}

function Report({ data }: { data: AnalyticsData }) {
  const peak = data.perDay.reduce((a, b) => (b.count > a.count ? b : a));
  return (
    <>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        <StatTile label={t.total} value={t.views(data.total)} />
        <StatTile label={t.perDayAvg} value={t.views(Math.round(data.total / data.days))} />
        <StatTile label={t.busiest} value={t.views(peak.count)} hint={day(peak.day)} className="col-span-2 sm:col-span-1" />
      </dl>
      <Card>
        <CardHeader>
          <CardTitle>{t.chartTitle}</CardTitle>
        </CardHeader>
        <CardBody>
          <DayChart data={data} peak={peak} />
        </CardBody>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>{t.areasTitle}</CardTitle>
        </CardHeader>
        <CardBody>
          <Areas data={data} />
        </CardBody>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>{t.topTitle}</CardTitle>
        </CardHeader>
        <CardBody>
          <TopPaths data={data} />
        </CardBody>
      </Card>
    </>
  );
}

const H = 120;

// DayChart draws a column per day. The SVG stretches to the card's width, so
// its columns are as wide as the range allows; the values are in the table below.
function DayChart({ data, peak }: { data: AnalyticsData; peak: { day: string; count: number } }) {
  const n = data.perDay.length;
  const max = Math.max(1, peak.count);
  const gap = n > 90 ? 0 : 0.2;
  return (
    <figure className="flex flex-col gap-1">
      <div className="flex items-stretch gap-2">
        <span className="w-10 shrink-0 text-right text-xs text-muted tabular-nums" aria-hidden>
          {t.views(max)}
        </span>
        <svg
          role="img"
          aria-label={t.chartLabel(data.days, data.total, day(peak.day), peak.count)}
          viewBox={`0 0 ${n} ${H}`}
          preserveAspectRatio="none"
          width="100%"
          height={H}
          className="block min-w-0 flex-1 border-b border-border"
        >
          {data.perDay.map((d, i) => {
            const h = (d.count / max) * H;
            return <rect key={d.day} x={i + gap / 2} y={H - h} width={1 - gap} height={h} className="fill-accent" />;
          })}
        </svg>
      </div>
      <div className="ml-12 flex justify-between text-xs text-muted tabular-nums" aria-hidden>
        <span>{day(data.from)}</span>
        <span>{day(data.to)}</span>
      </div>
      <details className="mt-2 text-sm">
        <summary className="cursor-pointer text-link">{t.showTable}</summary>
        <div className="mt-2 max-h-80 overflow-y-auto">
          <Table>
            <thead>
              <tr>
                <TH align="left">{t.dayCol}</TH>
                <TH>{t.viewsCol}</TH>
              </tr>
            </thead>
            <tbody>
              {data.perDay.map((d) => (
                <TR key={d.day}>
                  <TD align="left">{day(d.day)}</TD>
                  <TD>{t.views(d.count)}</TD>
                </TR>
              ))}
            </tbody>
          </Table>
        </div>
      </details>
    </figure>
  );
}

function Areas({ data }: { data: AnalyticsData }) {
  return (
    <Table>
      <thead>
        <tr>
          <TH align="left">{t.areaCol}</TH>
          <TH className="max-sm:hidden">{t.pagesCol}</TH>
          <TH>{t.viewsCol}</TH>
          <TH>{t.shareCol}</TH>
        </tr>
      </thead>
      <tbody>
        {data.areas.map((a) => (
          <TR key={a.area}>
            <TD align="left" wrap>
              {a.area === "capped" ? <span title={t.otherHint}>{t.areas.capped}</span> : t.areas[a.area]}
            </TD>
            <TD className="text-muted max-sm:hidden">{a.area === "capped" ? "–" : t.views(a.pages)}</TD>
            <TD>{t.views(a.count)}</TD>
            <TD className="text-muted">{pct.format(a.share)}</TD>
          </TR>
        ))}
      </tbody>
    </Table>
  );
}

function TopPaths({ data }: { data: AnalyticsData }) {
  return (
    <Table>
      <thead>
        <tr>
          <TH align="left">{t.pathCol}</TH>
          <TH>{t.viewsCol}</TH>
          <TH>{t.shareCol}</TH>
        </tr>
      </thead>
      <tbody>
        {data.top.map((p) => (
          <TR key={p.path}>
            <TD align="left" wrap className="break-all">
              {p.path === otherPaths ? <span title={t.otherHint}>{t.other}</span> : <Link to={p.path}>{p.path}</Link>}
            </TD>
            <TD>{t.views(p.count)}</TD>
            <TD className="text-muted">{pct.format(p.share)}</TD>
          </TR>
        ))}
      </tbody>
    </Table>
  );
}
