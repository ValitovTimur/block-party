"use strict";

// Bedrock creation controls. Only send overrides for rules the user changed.
const bedrockWorld = (() => {
  const ru = /^ru\b/i.test(navigator.language);
  const tr = (en, russian) => ru ? russian : en;
  const get = id => document.getElementById(id);
  const root = get("bedrock-world");
  const general = get("world-general");
  const options = get("world-options");
  const rules = new Map();
  const experiments = [];
  const sections = [];

  function node(tag, parent, className = "", text = "") {
    const el = document.createElement(tag);
    if (className) el.className = className;
    if (text) el.textContent = text;
    parent.append(el);
    return el;
  }

  function group(title) {
    const details = node("details", options, "world-group");
    const summary = node("summary", details, "", title);
    const count = node("span", summary, "world-count");
    const body = node("div", details, "world-grid");
    sections.push({ details, body, count });
    return body;
  }

  function control(parent, key, title, type, initial, help) {
    const label = node("label", parent, type === "checkbox" ? "world-switch" : "world-field");
    const text = node("span", label, "", title);
    if (help) node("small", text, "muted", help);
    const input = node(type === "select" ? "select" : "input", label);
    input.id = "world-" + key;
    if (type !== "select") input.type = type;
    if (type === "checkbox") input.defaultChecked = initial;
    else if (type !== "select") input.defaultValue = initial;
    return input;
  }

  function select(parent, key, title, choices, initial) {
    const el = control(parent, key, title, "select");
    for (const [value, label] of choices) el.add(new Option(label, value, value === initial, value === initial));
    return el;
  }
  const toggle = (parent, key, label, initial = false, hint = "") =>
    control(parent, key, label, "checkbox", initial, hint);
  function number(parent, key, label, initial, max) {
    const input = control(parent, key, label, "number", initial);
    input.min = 0;
    input.max = max;
    input.required = true;
    return input;
  }
  function rule(parent, key, label, initial) {
    const el = toggle(parent, key, label, initial);
    rules.set(key, el);
    return el;
  }

  const mode = select(general, "gameMode", tr("Game mode", "Режим игры"), [
    ["survival", tr("Survival", "Выживание")],
    ["creative", tr("Creative", "Творческий")],
    ["adventure", tr("Adventure", "Приключение")],
  ], "survival");
  const difficulty = select(general, "difficulty", tr("Difficulty", "Сложность"), [
    ["peaceful", tr("Peaceful", "Мирно")], ["easy", tr("Easy", "Легко")],
    ["normal", tr("Normal", "Нормально")], ["hard", tr("Hard", "Сложно")],
  ], "normal");

  const basics = node("div", options, "world-grid world-basics");
  const startingMap = toggle(basics, "startingMap", tr("Starting map", "Начальная карта"), false,
    tr("For each new player on first join", "Каждому игроку при первом входе"));
  const chest = toggle(basics, "bonusChest", tr("Bonus chest", "Бонусный сундук"), false,
    tr("One chest near world spawn", "Один сундук у точки появления мира"));
  rule(basics, "showcoordinates", tr("Show coordinates", "Показать координаты"), false);
  rule(basics, "showdaysplayed", tr("Show days played", "Показать прошедшие дни"), false);
  const flat = toggle(basics, "flat", tr("Flat world", "Плоский мир"));
  const hardcore = toggle(basics, "hardcore", tr("Hardcore", "Хардкор"));
  const flatInfo = node("p", options, "world-hint muted", tr(
    "Flat terrain replaces the landscape of the selected seed.",
    "В плоском мире рельеф из выбранного шаблона заменяется плоскостью."));
  const hardInfo = node("p", options, "world-hint", tr(
    "One life. Survival on Hard, with no starting items, cheats or respawns.",
    "Одна жизнь. Выживание на сложном уровне без карты, сундука, читов и возрождения."));
  const achievements = node("p", options, "world-hint", tr(
    "Creative mode or cheats disable achievements for this world.",
    "Творческий режим или читы отключают достижения в этом мире."));

  const advanced = group(tr("World rules", "Правила мира"));
  rule(advanced, "invisiblearmor", tr("Allow hidden armor", "Невидимая броня"), false);
  rule(advanced, "recipesunlock", tr("Recipe unlocking", "Разблокировка рецептов"), true);
  rule(advanced, "dofiretick", tr("Fire spreads", "Распространение огня"), true);
  rule(advanced, "tntexplodes", tr("TNT explodes", "Детонация динамита"), true);
  rule(advanced, "domobloot", tr("Mob loot", "Добыча из мобов"), true);
  rule(advanced, "naturalregeneration", tr("Natural regeneration", "Естественная регенерация"), true);
  rule(advanced, "dotiledrops", tr("Block drops", "Выпадение предметов из блоков"), true);
  rule(advanced, "respawnblocksexplode", tr("Respawn blocks explode", "Взрывы кроватей и якорей"), true);
  rule(advanced, "pvp", tr("Player vs player", "Урон между игроками"), true);
  const respawn = rule(advanced, "doimmediaterespawn", tr("Immediate respawn", "Мгновенное возрождение"), false);

  const sleep = group(tr("Sleep, spawn and simulation", "Сон, возрождение и симуляция"));
  const skip = toggle(sleep, "skipNight", tr("Sleep to skip night", "Пропуск ночи во сне"), true);
  const percent = control(sleep, "sleepingPercentage", tr("Players asleep", "Спящих игроков"), "range", 100);
  percent.min = 0;
  percent.max = 100;
  const value = node("span", percent.parentElement.querySelector("span"), "world-value");
  const radius = number(sleep, "spawnRadius", tr("Spawn radius in blocks (0–128)", "Радиус появления в блоках (0–128)"), 10, 128);
  const distance = select(sleep, "tickDistance", tr("Simulation distance", "Дистанция симуляции"),
    [4, 6, 8, 10, 12].map(n => [n, tr(n + " chunks", n + (n === 4 ? " чанка" : " чанков"))]), 4);

  const extra = group(tr("Cheats", "Читы"));
  const cheats = toggle(extra, "cheats", tr("Enable cheats", "Включить читы"));
  const cheatFields = node("fieldset", extra, "world-grid world-subset");
  const day = toggle(cheatFields, "alwaysDay", tr("Always day", "Всегда день"));
  rule(cheatFields, "keepinventory", tr("Keep inventory", "Сохранять инвентарь"), false);
  rule(cheatFields, "domobspawning", tr("Mob spawning", "Создание мобов"), true);
  rule(cheatFields, "mobgriefing", tr("Mob griefing", "Вредительство мобов"), true);
  rule(cheatFields, "doentitydrops", tr("Entity drops", "Добыча из сущностей"), true);
  rule(cheatFields, "doweathercycle", tr("Weather cycle", "Смена погоды"), true);
  rule(cheatFields, "commandblocksenabled", tr("Command blocks", "Командные блоки"), true);
  const education = toggle(cheatFields, "education", tr("Education features", "Функции Minecraft Education"));
  const tick = number(cheatFields, "randomTickSpeed", tr("Random tick speed (0–4096)", "Скорость случайных тактов (0–4096)"), 1, 4096);
  node("small", cheatFields, "muted world-tick-note", tr("The default is 1. High values can slow the server down.",
    "По умолчанию 1. Большие значения могут замедлить сервер."));

  const exp = group(tr("Experiments", "Эксперименты"));
  node("p", exp, "world-hint", tr("Experimental worlds may break after an update. These options are for new worlds only.",
    "После обновления экспериментальный мир может перестать работать. Выбор доступен только при создании."));
  for (const [id, label] of [
    ["villager_trades_rebalance", tr("Villager trade rebalancing", "Изменение торговли с селянами")],
    ["offhand_parity", tr("Offhand parity", "Паритет другой руки")],
    ["nether_spawning_balance", tr("Nether spawning balance", "Баланс появления мобов в Незере")],
    ["upcoming_creator_features", tr("Upcoming creator features", "Будущие возможности для авторов")],
    ["gametest", tr("Beta APIs", "Бета-версии API")],
    ["experimental_creator_cameras", tr("Experimental creator cameras", "Экспериментальные камеры")],
    ["voxel_shapes", tr("Voxel shapes", "Воксельные формы")],
  ]) experiments.push([id, toggle(exp, id, label)]);

  let beforeHardcore;
  function refresh() {
    const hard = hardcore.checked;
    const locked = [mode, difficulty, startingMap, chest, cheats, respawn];
    if (hard && !beforeHardcore) {
      beforeHardcore = [mode.value, difficulty.value, startingMap.checked, chest.checked, cheats.checked, respawn.checked];
      mode.value = "survival";
      difficulty.value = "hard";
      startingMap.checked = chest.checked = cheats.checked = respawn.checked = false;
    } else if (!hard && beforeHardcore) {
      [mode.value, difficulty.value, startingMap.checked, chest.checked, cheats.checked, respawn.checked] = beforeHardcore;
      beforeHardcore = null;
    }
    for (const el of locked) el.disabled = hard;
    flatInfo.hidden = !flat.checked;
    hardInfo.hidden = !hard;
    achievements.hidden = mode.value !== "creative" && !cheats.checked;
    cheatFields.disabled = !cheats.checked;
    percent.disabled = !skip.checked;
    value.textContent = !skip.checked ? "—" : percent.value === "0" ? tr("One player", "Один игрок") : percent.value + "%";
    percent.setAttribute("aria-valuetext", value.textContent);
    for (const { body, count } of sections) {
      const changed = [...body.querySelectorAll("input:enabled, select:enabled")].filter(el =>
        el.type === "checkbox" ? el.checked !== el.defaultChecked :
        el.tagName === "SELECT" ? !el.selectedOptions[0].defaultSelected : el.value !== el.defaultValue);
      count.textContent = changed.length ? tr("Changed · ", "Изменено · ") + changed.length : "";
    }
  }

  function read() {
    const changes = {};
    for (const [key, el] of rules) {
      if (!el.matches(":disabled") && el.checked !== el.defaultChecked) changes[key] = el.checked;
    }
    return {
      gameMode: mode.value, difficulty: difficulty.value, flat: flat.checked, hardcore: hardcore.checked,
      startingMap: startingMap.checked, bonusChest: chest.checked, rules: changes,
      tickDistance: Number(distance.value), spawnRadius: radius.valueAsNumber,
      sleepingPercentage: skip.checked ? percent.valueAsNumber : 101,
      cheats: cheats.checked, alwaysDay: cheats.checked && day.checked, education: cheats.checked && education.checked,
      randomTickSpeed: cheats.checked ? tick.valueAsNumber : 1,
      experiments: experiments.filter(([, el]) => el.checked).map(([id]) => id),
    };
  }
  root.addEventListener("input", refresh);
  root.addEventListener("change", refresh);
  root.form.addEventListener("reset", () => {
    beforeHardcore = null;
    for (const { details } of sections) details.open = false;
    queueMicrotask(refresh);
  });
  refresh();
  return { read };
})();
