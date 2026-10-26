import { SciencePage, ScienceArticlePage } from "@radar/features/science/science-pages";
import { notFound } from "next/navigation";
import { ChangesPage, EventDetailPage, EventsPage, ForecastDetailPage, ForecastsPage, RadarPage, TimelinePage, TopicPage, WeeklyReportPage } from "@radar/features/radar/radar-pages";

export default async function RadarRoute({ params }: { params: Promise<{ slug: string[] }> }) {
  const { slug } = await params;
  const path = slug.join("/");
  if (path === "science") return <SciencePage />;
  if (slug[0] === "science" && slug[1] && slug.length === 2) return <ScienceArticlePage key={slug[1]} slug={slug[1]} />;
  if (path === "radar") return <RadarPage />;
  if (slug[0] === "radar" && slug[1] && slug.length === 2) return <TopicPage slug={slug[1]} />;
  if (path === "events") return <EventsPage />;
  if (slug[0] === "events" && slug[1] && slug.length === 2) return <EventDetailPage id={slug[1]} />;
  if (path === "predictions") return <ForecastsPage />;
  if (slug[0] === "predictions" && slug[1] && slug.length === 2) return <ForecastDetailPage id={slug[1]} />;
  if (path === "timeline") return <TimelinePage />;
  if (path === "changes") return <ChangesPage />;
  if (path === "reports/weekly" || path === "reports/weekly/latest") return <WeeklyReportPage />;
  if (slug[0] === "reports" && slug[1] === "weekly" && slug[2] && slug.length === 3) return <WeeklyReportPage id={slug[2]} />;
  notFound();
}
