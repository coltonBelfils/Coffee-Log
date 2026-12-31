import { Card } from "../components/ui/Card";

export interface PlaceholderPageProps {
  title: string;
  subtitle: string;
  cardTitle: string;
  description: string;
}

export function PlaceholderPage({
  title,
  subtitle,
  cardTitle,
  description,
}: PlaceholderPageProps) {
  return (
    <div className="stack-md">
      <header className="page-header">
        <h1 className="page-title">{title}</h1>
        <p className="page-subtitle">{subtitle}</p>
      </header>
      <Card title={cardTitle} description={description} />
    </div>
  );
}
