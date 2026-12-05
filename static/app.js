const form = document.querySelector("#bookmark-form");
const titleInput = document.querySelector("#title");
const urlInput = document.querySelector("#url");
const descriptionInput = document.querySelector("#description");
const formHeading = document.querySelector("#form-heading");
const formMessage = document.querySelector("#form-message");
const saveButton = document.querySelector("#save-button");
const cancelEditButton = document.querySelector("#cancel-edit");
const bookmarkList = document.querySelector("#bookmark-list");
const bookmarkCount = document.querySelector("#bookmark-count");
const searchInput = document.querySelector("#search-input");
const resultLabel = document.querySelector("#result-label");
const emptyState = document.querySelector("#empty-state");
const emptyTitle = document.querySelector("#empty-title");
const emptyDescription = document.querySelector("#empty-description");
const emptyAddButton = document.querySelector("#empty-add");

let editingID = null;
let searchTimer = null;

async function request(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      ...(options.body ? { "Content-Type": "application/json" } : {}),
      ...options.headers,
    },
  });

  if (response.status === 204) return null;

  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(data.error || "Something went wrong. Please try again.");
  }
  return data;
}

async function loadBookmarks(search = "") {
  bookmarkList.replaceChildren(makeLoadingState());
  emptyState.classList.add("hidden");

  try {
    const query = search.trim() ? `?search=${encodeURIComponent(search.trim())}` : "";
    const bookmarks = await request(`/api/bookmarks${query}`);
    bookmarkCount.textContent = String(bookmarks.length);
    resultLabel.textContent = search.trim()
      ? `Search results for “${search.trim()}”`
      : "Everything you've saved";

    bookmarkList.replaceChildren();
    if (bookmarks.length === 0) {
      bookmarkList.classList.add("hidden");
      emptyState.classList.remove("hidden");
      const searching = Boolean(search.trim());
      emptyTitle.textContent = searching ? "No matching bookmarks" : "Your collection starts here";
      emptyDescription.textContent = searching
        ? "Try another title, URL, or keyword."
        : "Save your first useful link and it will be waiting for you right here.";
      emptyAddButton.classList.toggle("hidden", searching);
      return;
    }

    bookmarkList.classList.remove("hidden");
    emptyState.classList.add("hidden");
    bookmarks.forEach((bookmark) => bookmarkList.append(makeBookmarkCard(bookmark)));
  } catch (error) {
    bookmarkList.replaceChildren();
    const message = document.createElement("p");
    message.className = "loading-state error-state";
    message.textContent = error.message;
    bookmarkList.append(message);
    bookmarkCount.textContent = "—";
  }
}

function makeLoadingState() {
  const loading = document.createElement("div");
  loading.className = "loading-state";
  const spinner = document.createElement("span");
  spinner.className = "loader";
  const label = document.createElement("span");
  label.textContent = "Loading your bookmarks...";
  loading.append(spinner, label);
  return loading;
}

function makeBookmarkCard(bookmark) {
  const card = document.createElement("article");
  card.className = "bookmark-card";

  const topLine = document.createElement("div");
  topLine.className = "card-topline";
  const siteIcon = document.createElement("div");
  siteIcon.className = "site-icon";
  siteIcon.textContent = getInitial(bookmark.title);
  siteIcon.setAttribute("aria-hidden", "true");

  const actions = document.createElement("div");
  actions.className = "card-actions";
  const editButton = makeIconButton("Edit bookmark", "✎", () => beginEdit(bookmark));
  const deleteButton = makeIconButton("Delete bookmark", "×", () => deleteBookmark(bookmark));
  deleteButton.classList.add("delete");
  actions.append(editButton, deleteButton);
  topLine.append(siteIcon, actions);

  const title = document.createElement("h3");
  title.className = "bookmark-title";
  title.textContent = bookmark.title;
  title.title = bookmark.title;

  const description = document.createElement("p");
  description.className = "bookmark-description";
  description.textContent = bookmark.description || "No description added.";

  const url = document.createElement("a");
  url.className = "bookmark-url";
  url.href = bookmark.url;
  url.target = "_blank";
  url.rel = "noopener noreferrer";
  url.textContent = displayHost(bookmark.url);
  url.title = bookmark.url;

  const footer = document.createElement("div");
  footer.className = "card-footer";
  const date = document.createElement("span");
  date.className = "card-date";
  date.textContent = `ADDED ${formatDate(bookmark.created_at)}`;

  const navigate = document.createElement("a");
  navigate.className = "navigate-button";
  navigate.href = bookmark.url;
  navigate.target = "_blank";
  navigate.rel = "noopener noreferrer";
  navigate.append(document.createTextNode("Navigate "));
  const arrow = document.createElement("span");
  arrow.textContent = "↗";
  navigate.append(arrow);

  footer.append(date, navigate);
  card.append(topLine, title, description, url, footer);
  return card;
}

function makeIconButton(label, symbol, onClick) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "icon-button";
  button.setAttribute("aria-label", label);
  button.title = label;
  button.textContent = symbol;
  button.addEventListener("click", onClick);
  return button;
}

function getInitial(value) {
  const letter = (value || "B").trim().charAt(0);
  return letter ? letter.toUpperCase() : "B";
}

function displayHost(value) {
  try {
    return new URL(value).hostname.replace(/^www\./, "");
  } catch {
    return value;
  }
}

function formatDate(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "JUST NOW";
  return new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", year: "numeric" }).format(date).toUpperCase();
}

function beginEdit(bookmark) {
  editingID = bookmark.id;
  titleInput.value = bookmark.title;
  urlInput.value = bookmark.url;
  descriptionInput.value = bookmark.description || "";
  formHeading.textContent = "Edit bookmark";
  saveButton.querySelector("span:first-child").textContent = "Update bookmark";
  cancelEditButton.classList.remove("hidden");
  setFormMessage("");
  document.querySelector("#editor-panel").scrollIntoView({ behavior: "smooth", block: "start" });
  titleInput.focus({ preventScroll: true });
}

function resetForm() {
  editingID = null;
  form.reset();
  formHeading.textContent = "Add a bookmark";
  saveButton.querySelector("span:first-child").textContent = "Save bookmark";
  cancelEditButton.classList.add("hidden");
  setFormMessage("");
}

function setFormMessage(message, isSuccess = false) {
  formMessage.textContent = message;
  formMessage.classList.toggle("success", isSuccess);
}

async function deleteBookmark(bookmark) {
  const confirmed = window.confirm(`Delete “${bookmark.title}” from your bookmarks?`);
  if (!confirmed) return;

  try {
    await request(`/api/bookmarks/${bookmark.id}`, { method: "DELETE" });
    if (editingID === bookmark.id) resetForm();
    await loadBookmarks(searchInput.value);
  } catch (error) {
    window.alert(error.message);
  }
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  setFormMessage("");

  const payload = {
    title: titleInput.value.trim(),
    url: urlInput.value.trim(),
    description: descriptionInput.value.trim(),
  };

  if (!payload.title || !payload.url) {
    setFormMessage("Please provide both a title and a website URL.");
    return;
  }

  const wasEditing = editingID !== null;
  try {
    saveButton.disabled = true;
    saveButton.querySelector("span:first-child").textContent = wasEditing ? "Updating..." : "Saving...";
    const path = editingID ? `/api/bookmarks/${editingID}` : "/api/bookmarks";
    await request(path, {
      method: editingID ? "PUT" : "POST",
      body: JSON.stringify(payload),
    });
    resetForm();
    await loadBookmarks(searchInput.value);
    setFormMessage(wasEditing ? "Bookmark updated." : "Bookmark saved.", true);
  } catch (error) {
    setFormMessage(error.message);
  } finally {
    saveButton.disabled = false;
    saveButton.querySelector("span:first-child").textContent = editingID ? "Update bookmark" : "Save bookmark";
  }
});

cancelEditButton.addEventListener("click", resetForm);
emptyAddButton.addEventListener("click", () => {
  resetForm();
  titleInput.focus();
  document.querySelector("#editor-panel").scrollIntoView({ behavior: "smooth", block: "start" });
});

searchInput.addEventListener("input", () => {
  window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(() => loadBookmarks(searchInput.value), 220);
});

document.addEventListener("keydown", (event) => {
  if (event.key === "/" && !["INPUT", "TEXTAREA"].includes(document.activeElement.tagName)) {
    event.preventDefault();
    searchInput.focus();
  }
  if (event.key === "Escape" && document.activeElement === searchInput) {
    searchInput.value = "";
    loadBookmarks();
    searchInput.blur();
  }
});

loadBookmarks();
