import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import type { CreateListRequest, User, UserList } from "../api/client";
import { ListForm } from "../components/ListForm";
import { Button } from "../components/ui/Button";
import { Notice } from "../components/ui/Notice";
import { SkeletonList } from "../components/ui/Skeleton";
import { useCreateListMutation, useListsQuery } from "../state/lists";
import "./BeansLibraryPage.css";
import "./ShopDetailPage.css";
import "./ListsPage.css";

function formatItemCount(count: number): string {
  return count === 1 ? "1 item" : `${count} items`;
}

interface ListCardProps {
  list: UserList;
  showVisibility?: boolean;
  showOwner?: boolean;
}

function ListCard({ list, showVisibility = false, showOwner = false }: ListCardProps) {
  return (
    <article className="catalog-card list-card">
      <div className="catalog-card__header">
        <Link to={`/lists/${list.id}`} className="catalog-card__title">
          {list.name}
        </Link>
        <span className="list-card__count">{formatItemCount(list.item_count)}</span>
      </div>
      {showOwner ? <p className="catalog-card__subtitle">By {list.owner_display_name}</p> : null}
      {list.description ? <p className="list-card__description">{list.description}</p> : null}
      {showVisibility && list.visibility === "public" ? (
        <div className="detail-chip-list">
          <span className="shop-pill shop-pill--neutral">Public</span>
        </div>
      ) : null}
    </article>
  );
}

export interface ListsPageProps {
  currentUser: User;
  userCount?: number;
}

export function ListsPage({ currentUser, userCount = 1 }: ListsPageProps) {
  const isMultiUser = userCount > 1;
  const listsQuery = useListsQuery();
  const createList = useCreateListMutation();
  const [creating, setCreating] = useState(false);
  const newListRef = useRef<HTMLButtonElement>(null);
  const wasCreating = useRef(false);

  // The form replaces the button that opened it, so hand focus back when it closes.
  useEffect(() => {
    if (wasCreating.current && !creating) {
      newListRef.current?.focus();
    }
    wasCreating.current = creating;
  }, [creating]);

  const mine = listsQuery.data?.filter((list) => list.owner_id === currentUser.id) ?? [];
  const others = isMultiUser
    ? (listsQuery.data?.filter((list) => list.owner_id !== currentUser.id) ?? [])
    : [];

  function handleCreate(values: Partial<CreateListRequest>) {
    createList.mutate(
      { ...values, name: values.name ?? "" },
      { onSuccess: () => setCreating(false) },
    );
  }

  return (
    <div className="catalog-page">
      <header className="catalog-header">
        <div className="page-header">
          <h1 className="page-title">Lists</h1>
          <p className="page-subtitle">Shops, roasters, beans and drinks worth keeping together.</p>
        </div>
        {!creating ? (
          <Button
            ref={newListRef}
            onClick={() => {
              createList.reset();
              setCreating(true);
            }}
          >
            New list
          </Button>
        ) : null}
      </header>

      {creating ? (
        <ListForm
          isMultiUser={isMultiUser}
          pending={createList.isPending}
          error={createList.error?.message ?? null}
          onSubmit={handleCreate}
          onCancel={() => setCreating(false)}
        />
      ) : null}

      {listsQuery.data ? (
        <>
          <section className="list-section" aria-label="Your lists">
            {others.length > 0 ? <h2 className="list-section__title">Your lists</h2> : null}
            <div className="catalog-grid">
              {mine.map((list) => (
                <ListCard key={list.id} list={list} showVisibility={isMultiUser} />
              ))}
            </div>
          </section>
          {others.length > 0 ? (
            <section className="list-section" aria-labelledby="other-lists-h">
              <h2 id="other-lists-h" className="list-section__title">
                From other members
              </h2>
              <div className="catalog-grid">
                {others.map((list) => (
                  <ListCard key={list.id} list={list} showOwner />
                ))}
              </div>
            </section>
          ) : null}
        </>
      ) : listsQuery.isError ? (
        <>
          <Notice tone="error">Unable to load lists: {listsQuery.error.message}</Notice>
          <div>
            <Button variant="secondary" onClick={() => void listsQuery.refetch()}>
              Retry
            </Button>
          </div>
        </>
      ) : (
        <>
          <p className="sr-only" role="status">
            Loading lists…
          </p>
          <SkeletonList />
        </>
      )}
    </div>
  );
}
