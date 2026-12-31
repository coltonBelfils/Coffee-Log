import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiProblemError, type ListTargetType, type User, type UserListItem } from "../api/client";
import { ListForm } from "../components/ListForm";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { SkeletonDetail } from "../components/ui/Skeleton";
import {
  useDeleteListMutation,
  useListDetailQuery,
  useListMembershipMutation,
  useUpdateListMutation,
} from "../state/lists";
import "./BeansLibraryPage.css";
import "./ShopDetailPage.css";
import "./ListsPage.css";

const TARGET_LABELS: Record<ListTargetType, string> = {
  shop: "Shop",
  roaster: "Roaster",
  bean: "Bean",
  menu_item: "Menu item",
};

function itemHref(item: UserListItem): string {
  switch (item.target_type) {
    case "shop":
      return `/shops/${item.target_id}`;
    case "roaster":
      return `/roasters/${item.target_id}`;
    case "bean":
      return `/beans/${item.target_id}`;
    case "menu_item":
      return `/shops/${item.shop_id ?? ""}`;
  }
}

function BackLink() {
  return (
    <Link to="/lists" className="detail-back-link">
      ← Lists
    </Link>
  );
}

export interface ListDetailPageProps {
  currentUser: User;
  userCount?: number;
}

export function ListDetailPage({ currentUser, userCount = 1 }: ListDetailPageProps) {
  const { listId = "" } = useParams<{ listId: string }>();
  const navigate = useNavigate();
  const isMultiUser = userCount > 1;

  const detailQuery = useListDetailQuery(listId);
  const updateList = useUpdateListMutation(listId);
  const deleteList = useDeleteListMutation(listId);
  const membership = useListMembershipMutation();

  const [editing, setEditing] = useState(false);
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [removedItem, setRemovedItem] = useState<UserListItem | null>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const undoRef = useRef<HTMLButtonElement>(null);

  // The Remove button disappears with its row; Undo is the natural next stop.
  useEffect(() => {
    if (removedItem) {
      undoRef.current?.focus({ preventScroll: true });
    }
  }, [removedItem]);

  const notFound = detailQuery.error instanceof ApiProblemError && detailQuery.error.status === 404;
  if (notFound) {
    return (
      <div className="shop-detail-page">
        <BackLink />
        <Card
          title="List not found"
          description="It may have been deleted, or its owner may have made it private."
        >
          <div>
            <Link to="/lists" className="ui-button ui-button--secondary">
              Back to Lists
            </Link>
          </div>
        </Card>
      </div>
    );
  }

  if (!detailQuery.data) {
    return (
      <div className="shop-detail-page">
        <BackLink />
        {detailQuery.isError ? (
          <>
            <Notice tone="error">Unable to load list: {detailQuery.error.message}</Notice>
            <div>
              <Button variant="secondary" onClick={() => void detailQuery.refetch()}>
                Retry
              </Button>
            </div>
          </>
        ) : (
          <>
            <p className="sr-only" role="status">
              Loading list…
            </p>
            <SkeletonDetail />
          </>
        )}
      </div>
    );
  }

  const { list, items } = detailQuery.data;
  const isOwner = list.owner_id === currentUser.id;

  function closeEditor() {
    setEditing(false);
    headingRef.current?.focus();
  }

  function setSaved(item: UserListItem, saved: boolean) {
    membership.mutate(
      { listId, targetType: item.target_type, targetId: item.target_id, saved },
      {
        onSuccess: () => {
          setRemovedItem(saved ? null : item);
          if (saved) {
            headingRef.current?.focus({ preventScroll: true });
          }
        },
      },
    );
  }

  return (
    <div className="shop-detail-page">
      <BackLink />

      <header className="detail-header">
        <div className="detail-header__main">
          <h1 ref={headingRef} tabIndex={-1} className="page-title list-detail__heading">
            {list.name}
          </h1>
          {!isOwner ? <p className="page-subtitle">By {list.owner_display_name}</p> : null}
          {list.description ? <p className="list-detail__description">{list.description}</p> : null}
          {isMultiUser && isOwner ? (
            <div className="detail-header__pills">
              <span className="shop-pill shop-pill--neutral">
                {list.visibility === "public" ? "Public" : "Private"}
              </span>
            </div>
          ) : null}
        </div>
        {isOwner && !editing ? (
          <div className="detail-header__actions">
            <Button
              variant="secondary"
              onClick={() => {
                updateList.reset();
                setConfirmingDelete(false);
                setEditing(true);
              }}
            >
              Edit list
            </Button>
            {!list.is_system && !confirmingDelete ? (
              <Button variant="ghost" onClick={() => setConfirmingDelete(true)}>
                Delete list
              </Button>
            ) : null}
          </div>
        ) : null}
      </header>

      {confirmingDelete ? (
        <div className="detail-inline-confirm" role="group" aria-label="Confirm delete list">
          <span className="detail-muted">
            Delete this list? The things saved in it stay in your catalog.
          </span>
          <Button
            variant="destructive"
            autoFocus
            loading={deleteList.isPending}
            onClick={() =>
              deleteList.mutate(undefined, {
                onSuccess: () => navigate("/lists", { replace: true }),
              })
            }
          >
            Confirm delete
          </Button>
          <Button
            variant="ghost"
            disabled={deleteList.isPending}
            onClick={() => {
              setConfirmingDelete(false);
              headingRef.current?.focus();
            }}
          >
            Cancel
          </Button>
        </div>
      ) : null}
      {deleteList.isError ? <Notice tone="error">{deleteList.error.message}</Notice> : null}

      {editing ? (
        <ListForm
          list={list}
          isMultiUser={isMultiUser}
          pending={updateList.isPending}
          error={updateList.error?.message ?? null}
          onSubmit={(values) => updateList.mutate(values, { onSuccess: closeEditor })}
          onCancel={closeEditor}
        />
      ) : null}

      {membership.isError ? (
        <Notice tone="error">Couldn't update this list: {membership.error.message}</Notice>
      ) : null}
      {items.length === 0 ? (
        <p className="page-subtitle">
          {isOwner
            ? "Nothing saved here yet. Use “Save to list” on any shop, roaster, bean or menu item."
            : "Nothing saved here yet."}
        </p>
      ) : (
        <div className="catalog-item-list list-items">
          {items.map((item) => (
            <article key={`${item.target_type}:${item.target_id}`} className="catalog-item-row">
              <div className="catalog-item-row__top">
                <div className="catalog-item-row__main">
                  <Link to={itemHref(item)} className="catalog-item-row__title">
                    {item.name}
                  </Link>
                  <div className="detail-chip-list">
                    <span className="shop-fact-chip">{TARGET_LABELS[item.target_type]}</span>
                    {item.subtitle ? <span className="detail-muted">{item.subtitle}</span> : null}
                  </div>
                </div>
                {isOwner ? (
                  <Button
                    variant="ghost"
                    aria-label={`Remove ${item.name}`}
                    disabled={membership.isPending}
                    onClick={() => setSaved(item, false)}
                  >
                    Remove
                  </Button>
                ) : null}
              </div>
            </article>
          ))}
        </div>
      )}

      {removedItem ? (
        <div className="list-detail__undo">
          <Notice tone="info">
            <div className="row-between">
              <span>Removed {removedItem.name}.</span>
              <Button ref={undoRef} variant="secondary" onClick={() => setSaved(removedItem, true)}>
                Undo
              </Button>
            </div>
          </Notice>
        </div>
      ) : null}
    </div>
  );
}
