"use strict";

// Bedrock's Seed Templates, documented at https://minecraft.wiki/w/Seed_templates.
// Keep the seed as text all the way to Go. Many values exceed Number.MAX_SAFE_INTEGER.
const seedGallery = (() => {
  const builtIn = [
    ["Deep Dark", "-6778246788154565662", "Тёмные глубины"],
    ["Mangrove Swamp", "8531363911024590720", "Мангровое болото"],
    ["Snowy Village", "-321707274", "Снежная деревня"],
    ["Jagged Peaks", "297", "Зубчатые пики"],
    ["Bamboo Forest", "835314931", "Бамбуковый лес"],
    ["Taiga Village", "-1943825025", "Деревня в тайге"],
    ["Winding River", "-1674197430", "Извилистая река"],
    ["Coastal Village", "-1251937210", "Прибрежная деревня"],
    ["Abandoned Village", "-1834063422", "Заброшенная деревня"],
    ["Desert Village", "1738801", "Пустынная деревня"],
    ["Ocean Monument Ahead", "2052062", "Подводный храм"],
    ["Mesa Plateau", "288858475", "Плато Меса"],
    ["Outpost Ahead", "300746916", "Аванпост"],
    ["Spooky Mansion", "165605352", "Лесной особняк"],
    ["Taiga Bay", "1371621129", "Таёжная бухта"],
    ["Stronghold Below", "22061", "Подземная крепость"],
    ["Forest Glade", "1246877709", "Лесная поляна"],
    ["Epic Jungle", "442812649", "Густые джунгли"],
    ["Mushroom Island", "-4021567764695071752", "Грибной остров"],
    ["Sulfur Cave", "-34158516305", "Серная пещера"],
    ["Survival Island", "-5419764247332618627", "Остров выживания"],
    ["Trial Chambers", "-5082156891300789959", "Камеры испытаний"],
    ["Dappled Forest", "-190780752", "Пёстрый лес"],
    ["Cherry Grove", "5890866665536842607", "Вишнёвая роща"],
    ["Sunflower Field", "7465006182408109594", "Поле подсолнухов"],
    ["Pale Garden", "3515201313347228787", "Бледный сад"],
    ["Lush Caves", "-1597699456", "Пышные пещеры"],
  ].map(([name, seed, ru]) => ({ name, seed, ru }));
  // Added in 26.70. This card has no bundled illustration.
  const iceCave = { name: "Ice Cave", seed: "6549320255851000375", ru: "Ледяная пещера" };
  let templates = builtIn;
  const byID = id => document.getElementById(id);
  const input = byID("add-seed");
  const picker = byID("seed-picker");
  const search = byID("seed-search");
  const results = byID("seed-results");
  const browse = byID("browse-seeds");
  const reset = byID("reset-seed");
  const note = byID("seed-note");
  const detail = byID("seed-detail");
  const previews = new Map();
  let matches = [];
  let current;
  const ru = /^ru\b/i.test(navigator.language);
  if (ru) {
    input.labels[0].textContent = "Сид мира";
    input.placeholder = "Пустое поле — случайный сид";
    note.textContent = "Выбери шаблон или введи число.";
    reset.textContent = "Сбросить";
    byID("seed-title").textContent = "Шаблоны Bedrock";
    byID("close-seeds").setAttribute("aria-label", "Закрыть шаблоны");
    search.placeholder = "Название или сид";
    search.setAttribute("aria-label", "Поиск шаблона");
    byID("seed-detail-close").setAttribute("aria-label", "Закрыть просмотр");
    byID("seed-detail-choose").textContent = "Выбрать сид";
    byID("seed-prev").setAttribute("aria-label", "Предыдущий шаблон");
    byID("seed-next").setAttribute("aria-label", "Следующий шаблон");
    byID("seed-empty").textContent = "Попробуй другое название или номер сида.";
  }
  const hint = note.textContent;
  const featured = ["Cherry Grove", "Snowy Village", "Survival Island", "Jagged Peaks"]
    .map(name => templates.find(t => t.name === name));
  const title = t => ru ? t.ru : t.name;
  const normalize = s => s.trim().toLowerCase().replaceAll("ё", "е");

  function sourceNote() {
    const text = ru ? "Превью Bedrock" : "Bedrock previews";
    const fallback = ru ? "Авторские иллюстрации" : "Artist illustrations";
    const info = ru ? "Точка появления зависит от версии игры." : "Your spawn may vary with the game version.";
    byID("seed-source").textContent = (previews.size ? text + " · " + previews.size + "/" + templates.length : fallback) + ". " + info;
    browse.textContent = ru ? "Все шаблоны (" + templates.length + ")" : "Browse all " + templates.length + " templates";
  }

  // Only request a site's private images after opening the authenticated add form.
  async function loadPreviews() {
    let files;
    try { files = await api("/api/seed-previews"); } catch { files = []; }
    previews.clear();
    for (const t of [...builtIn, iceCave]) {
      const file = [t.seed + ".png", t.seed + ".jpg"].find(f => Array.isArray(files) && files.includes(f));
      if (file) previews.set(t.seed, "/api/seed-previews/" + file);
    }
    templates = previews.has(iceCave.seed) ? [...builtIn, iceCave] : builtIn;
    sourceNote();
    update();
    if (picker.open && !detail.open) showResults();
    if (detail.open) refreshPhotos();
  }

  function refreshPhotos() {
    for (const img of document.querySelectorAll("img[data-seed]")) {
      const t = templates.find(item => item.seed === img.dataset.seed);
      if (!t) continue;
      const large = img.parentElement === byID("seed-detail-photo");
      if (previews.has(t.seed) !== img.classList.contains("seed-original")) img.replaceWith(photo(t, large));
    }
  }

  function photo(t, large = false) {
    const img = document.createElement("img");
    img.dataset.seed = t.seed;
    img.alt = large ? title(t) : "";
    const url = previews.get(t.seed);
    if (large) {
      byID("seed-detail-credit").textContent = url ? "Minecraft Bedrock · Mojang" :
        (ru ? "Авторская иллюстрация" : "Artist illustration");
      const original = byID("seed-original-link");
      original.hidden = !url;
      if (url) original.href = url;
      else original.removeAttribute("href");
    }
    if (url) {
      img.className = "seed-original";
      img.addEventListener("error", () => {
        if (previews.get(t.seed) !== url || !img.isConnected) return;
        previews.delete(t.seed);
        if (t === iceCave) {
          if (current === t) detail.close();
          templates = builtIn;
          update();
          if (picker.open) showResults();
        }
        sourceNote();
        refreshPhotos();
      }, {once: true});
    }
    if (!large) img.loading = "lazy";
    img.src = url ? url + (large ? "" : "?size=tile") :
      "seeds/" + t.name.toLowerCase().replaceAll(" ", "-") + ".png";
    return img;
  }

  function choose(t) {
    if (detail.open) detail.close();
    if (picker.open) picker.close();
    input.value = t.seed;
    update();
    byID("seed-shortcuts").querySelector('[aria-pressed="true"]')?.focus({ preventScroll: true });
  }

  function preview(t) {
    current = t;
    byID("seed-detail-name").textContent = title(t);
    byID("seed-detail-number").textContent = t.seed;
    byID("seed-detail-photo").replaceChildren(photo(t, true));
    byID("seed-position").textContent = (matches.indexOf(t) + 1) + " / " + matches.length;
    byID("seed-prev").disabled = byID("seed-next").disabled = matches.length < 2;
    if (!detail.open) detail.showModal();
  }

  function step(delta) {
    preview(matches[(matches.indexOf(current) + delta + matches.length) % matches.length]);
  }
  byID("seed-prev").addEventListener("click", () => step(-1));
  byID("seed-next").addEventListener("click", () => step(1));
  byID("seed-detail-close").addEventListener("click", () => detail.close());
  byID("seed-detail-choose").addEventListener("click", () => choose(current));
  detail.addEventListener("keydown", event => {
    if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
      event.preventDefault();
      step(event.key === "ArrowRight" ? 1 : -1);
    }
  });

  function tile(t, full) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "seed-tile";
    button.title = [t.name, t.seed].join(" · ");
    button.setAttribute("aria-pressed", String(t.seed === input.value.trim()));
    const caption = document.createElement("span");
    caption.textContent = title(t);
    caption.dataset.art = ru ? "Рисунок" : "Art";
    if (full) {
      const code = document.createElement("small");
      code.textContent = t.seed;
      caption.append(code);
    }
    button.append(photo(t), caption);
    button.addEventListener("click", () => choose(t));
    if (!full) return button;
    const card = document.createElement("div");
    card.className = "seed-card";
    const zoom = byID("seed-zoom-button").content.firstElementChild.cloneNode(true);
    zoom.title = (ru ? "Увеличить · " : "Enlarge · ") + title(t);
    zoom.setAttribute("aria-label", zoom.title);
    zoom.addEventListener("click", () => preview(t));
    card.append(button, zoom);
    return card;
  }

  function showResults() {
    const query = normalize(search.value);
    matches = templates.filter(t => normalize(t.name + " " + t.ru + " " + t.seed).includes(query));
    results.replaceChildren(...matches.map(t => tile(t, true)));
    results.scrollTop = 0;
    byID("seed-empty").hidden = matches.length > 0;
  }

  function update() {
    const value = input.value.trim();
    const chosen = templates.find(t => t.seed === value);
    let error = "";
    if (value && (!/^[+-]?\d{1,19}$/.test(value) || BigInt.asIntN(64, BigInt(value)) !== BigInt(value))) {
      error = ru ? "Введи целое число от −9223372036854775808 до 9223372036854775807." :
        "Enter a whole number from −9223372036854775808 to 9223372036854775807.";
    }
    input.setCustomValidity(error);
    input.setAttribute("aria-invalid", String(!!error));
    reset.hidden = !input.value;
    note.classList.toggle("error", !!error);
    note.textContent = error || (chosen ? title(chosen) : value ? (ru ? "Свой сид" : "Custom seed") : hint);
    const list = chosen && !featured.includes(chosen) ? [chosen, ...featured.slice(0, 3)] : featured;
    byID("seed-shortcuts").replaceChildren(...list.map(t => tile(t, false)));
  }

  if (ru) byID("seed-original-link").textContent = "Открыть оригинал ↗";
  browse.addEventListener("click", () => {
    search.value = "";
    showResults();
    picker.showModal();
    results.querySelector('[aria-pressed="true"]')?.scrollIntoView({ block: "nearest" });
  });
  byID("close-seeds").addEventListener("click", () => picker.close());
  search.addEventListener("input", showResults);
  input.addEventListener("input", update);
  reset.addEventListener("click", () => {
    input.value = "";
    update();
    input.focus();
  });
  input.form.addEventListener("reset", () => {
    detail.close();
    picker.close();
    queueMicrotask(update);
  });
  window.addEventListener("hashchange", () => { detail.close(); picker.close(); });
  sourceNote();
  update();
  return { loadPreviews };
})();
