import type { ListTargetType, User, UserList, UserListItem } from "../api/client";

export const listOwner: User = {
  id: "u1",
  email: "owner@example.com",
  display_name: "Owner",
  role: "admin",
  created_at: "2026-01-01T00:00:00Z",
};

export function makeList(overrides: Partial<UserList> & Pick<UserList, "id" | "name">): UserList {
  return {
    owner_id: listOwner.id,
    owner_display_name: listOwner.display_name,
    description: null,
    is_system: false,
    system_kind: null,
    visibility: "private",
    item_count: 0,
    contains_target: null,
    created_at: "2026-02-01T00:00:00Z",
    updated_at: "2026-02-01T00:00:00Z",
    ...overrides,
  };
}

export function makeItem(
  overrides: Partial<UserListItem> & Pick<UserListItem, "list_id" | "target_id" | "name">,
): UserListItem {
  return {
    target_type: "shop",
    subtitle: null,
    shop_id: null,
    added_at: "2026-02-02T00:00:00Z",
    ...overrides,
  };
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problem(status: number, detail: string): Response {
  return json({ type: "about:blank", title: detail, status, detail }, status);
}

/** An in-memory stand-in for the /lists endpoints, so tests can assert on what was stored. */
export class ListsServer {
  requests: { method: string; path: string; body: Record<string, unknown> | null }[] = [];
  /** Set to make the next matching request fail once: "METHOD /path". */
  failNext: string | null = null;

  constructor(
    public lists: UserList[],
    public items: UserListItem[] = [],
  ) {}

  count(method: string): number {
    return this.requests.filter((r) => r.method === method).length;
  }

  private view(list: UserList, type: string | null, id: string | null): UserList {
    const items = this.items.filter((it) => it.list_id === list.id);
    return {
      ...list,
      item_count: items.length,
      contains_target:
        type && id ? items.some((it) => it.target_type === type && it.target_id === id) : null,
    };
  }

  fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const request = input instanceof Request ? input : new Request(input, init);
    const url = new URL(request.url);
    const path = url.pathname.replace("/api/v1", "");
    const text = await request.text();
    const body = text ? (JSON.parse(text) as Record<string, unknown>) : null;
    this.requests.push({ method: request.method, path, body });

    if (this.failNext === `${request.method} ${path}`) {
      this.failNext = null;
      return problem(500, "Something broke");
    }

    const type = url.searchParams.get("target_type");
    const targetId = url.searchParams.get("target_id");
    if (path === "/lists" && request.method === "GET") {
      return json({ items: this.lists.map((l) => this.view(l, type, targetId)) });
    }
    if (path === "/lists" && request.method === "POST") {
      const created = makeList({
        id: `l-new-${this.lists.length}`,
        name: body?.name as string,
        description: (body?.description as string | null) ?? null,
        visibility: (body?.visibility as UserList["visibility"]) ?? "private",
      });
      this.lists.push(created);
      return json(created, 201);
    }

    const itemPath = /^\/lists\/([^/]+)\/items\/([^/]+)\/([^/]+)$/.exec(path);
    if (itemPath) {
      const [, listId, targetType, id] = itemPath as unknown as [string, string, string, string];
      const removed = this.items.find(
        (it) => it.list_id === listId && it.target_type === targetType && it.target_id === id,
      );
      this.items = this.items.filter((it) => it !== removed);
      if (request.method === "PUT") {
        this.items.unshift(
          makeItem({
            list_id: listId,
            target_type: targetType as ListTargetType,
            target_id: id,
            name: `Item ${id}`,
          }),
        );
      }
      return new Response(null, { status: 204 });
    }

    const list = this.lists.find((l) => path === `/lists/${l.id}`);
    if (!list) {
      return problem(404, "List not found");
    }
    if (request.method === "PATCH") {
      Object.assign(list, body);
      return json(this.view(list, null, null));
    }
    if (request.method === "DELETE") {
      this.lists = this.lists.filter((l) => l !== list);
      return new Response(null, { status: 204 });
    }
    return json({
      list: this.view(list, null, null),
      items: this.items.filter((it) => it.list_id === list.id),
    });
  };
}
