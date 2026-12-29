"use strict";

// Bedrock's Seed Templates, documented at https://minecraft.wiki/w/Seed_templates.
// Keep the seed as text all the way to Go. Many values exceed Number.MAX_SAFE_INTEGER.
(() => {
  const templates = [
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
  const byID = id => document.getElementById(id);
  const input = byID("add-seed");
  const picker = byID("seed-picker");
  const search = byID("seed-search");
  const results = byID("seed-results");
  const browse = byID("browse-seeds");
  const reset = byID("reset-seed");
  const note = byID("seed-note");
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
    picker.querySelector("p").textContent = "Иллюстрации показывают тип местности. Точка появления зависит от версии Bedrock.";
    byID("seed-empty").textContent = "Попробуй другое название или номер сида.";
  }
  const hint = note.textContent;
  const featured = ["Cherry Grove", "Snowy Village", "Survival Island", "Jagged Peaks"]
    .map(name => templates.find(t => t.name === name));
  const title = t => ru ? t.ru : t.name;
  const normalize = s => s.trim().toLowerCase().replaceAll("ё", "е");

  function tile(t, full) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "seed-tile";
    button.title = [t.name, t.seed].join(" · ");
    button.setAttribute("aria-pressed", String(t.seed === input.value.trim()));
    const image = document.createElement("img");
    image.alt = "";
    image.src = "seeds/" + t.name.toLowerCase().replaceAll(" ", "-") + ".png";
    const caption = document.createElement("span");
    caption.textContent = title(t);
    if (full) {
      const code = document.createElement("small");
      code.textContent = t.seed;
      caption.append(code);
    }
    button.append(image, caption);
    button.addEventListener("click", () => {
      if (picker.open) picker.close();
      input.value = t.seed;
      update();
      if (!full) byID("seed-shortcuts").querySelector('[aria-pressed="true"]').focus({ preventScroll: true });
    });
    return button;
  }

  function showResults() {
    const query = normalize(search.value);
    const matches = templates.filter(t => normalize(t.name + " " + t.ru + " " + t.seed).includes(query));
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

  browse.textContent = ru ? "Все шаблоны (" + templates.length + ")" : "Browse all " + templates.length + " templates";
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
    picker.close();
    queueMicrotask(update);
  });
  window.addEventListener("hashchange", () => picker.close());
  update();
})();
