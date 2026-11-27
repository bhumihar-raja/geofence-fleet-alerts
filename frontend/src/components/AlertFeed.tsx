import type { FeedItem } from "../hooks/useAlertStream";
import { CategoryChip, clock, coords, EmptyState } from "./ui";

function modifier(item: FeedItem): string {
  switch (item.category) {
    case "restricted_zone":
      return " is-restricted";
    case "delivery_zone":
      return " is-delivery";
    case "toll_zone":
      return " is-toll";
    case "customer_area":
      return " is-customer";
    default:
      return "";
  }
}

export function AlertFeed({
  items,
  emptyHint,
}: {
  items: FeedItem[];
  emptyHint: string;
}) {
  if (items.length === 0) {
    return (
      <EmptyState
        title="No alerts yet"
        body={emptyHint}
      />
    );
  }

  return (
    <div className="feed">
      {items.map((item) => (
        <article key={item.id} className={`feed-item${modifier(item)}`}>
          <div style={{ minWidth: 0, flex: "1 1 auto" }}>
            <p className="title">
              {item.eventType === "entry" ? "Entry" : "Exit"} ·{" "}
              <CategoryChip category={item.category} />
            </p>
            <p className="body">
              <strong>{item.vehicleNumber}</strong>{" "}
              {item.eventType === "entry" ? "entered" : "left"}{" "}
              {item.geofenceName}
            </p>
            <p className="meta">
              {item.driverName ? `${item.driverName} · ` : ""}
              {coords(item.latitude, item.longitude)} · {clock(item.timestamp)}
              {item.source === "history" && " · via polling"}
            </p>
          </div>
        </article>
      ))}
    </div>
  );
}
