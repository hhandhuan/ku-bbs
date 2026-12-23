(() => {
  const card = document.getElementById("forumWeatherCard");
  if (!card) return;

  const STORAGE_CITY_KEY = "kubbs_weather_city_v1";
  const STORAGE_CACHE_KEY = "kubbs_weather_cache_v1";
  const CACHE_TTL_MS = 30 * 60 * 1000;

  const PRESET_CITIES = [
    { name: "北京", lat: 39.9042, lon: 116.4074 },
    { name: "上海", lat: 31.2304, lon: 121.4737 },
    { name: "广州", lat: 23.1291, lon: 113.2644 },
    { name: "深圳", lat: 22.5431, lon: 114.0579 },
    { name: "杭州", lat: 30.2741, lon: 120.1551 },
    { name: "成都", lat: 30.5728, lon: 104.0668 },
    { name: "南京", lat: 32.0603, lon: 118.7969 },
    { name: "武汉", lat: 30.5928, lon: 114.3055 },
    { name: "西安", lat: 34.3416, lon: 108.9398 },
    { name: "重庆", lat: 29.5630, lon: 106.5516 },
    { name: "厦门", lat: 24.4798, lon: 118.0894 },
    { name: "哈尔滨", lat: 45.8038, lon: 126.5350 }
  ];

  const SKY_QUIPS = {
    sunny: {
      icon: "☀️",
      list: [
        "晴空万里，适合把草稿发出来晒晒太阳",
        "光线很好，今天写的代码大概率零 Bug",
        "窗外大太阳，记得活动下颈椎再刷帖"
      ]
    },
    "clear-night": {
      icon: "🌙",
      list: [
        "夜深星朗，深夜逛论坛的都是同道中人",
        "今晚月色不错，写完这行就早点休息吧",
        "星光微亮，适合翻几篇安静的技术长文"
      ]
    },
    cloudy: {
      icon: "☁️",
      list: [
        "云层柔和不刺眼，今天屏幕和眼睛很舒服",
        "阴晴不定的天，来社区看看大家在聊啥",
        "微风多云，宜重构、宜摸鱼、宜留评论"
      ]
    },
    rainy: {
      icon: "🌧️",
      list: [
        "窗外滴答下雨，最适合缩在工位逛论坛",
        "雨声自带白噪音，看长帖特别容易专注",
        "出门别忘带伞，或者留在社区躲躲雨"
      ]
    },
    snowy: {
      icon: "❄️",
      list: [
        "窗外飘雪了，泡杯热饮来社区聊两句",
        "天冷手凉，先签个到领点酷币暖暖手",
        "下雪天最配热咖啡和一篇折腾分享"
      ]
    },
    storm: {
      icon: "⛈️",
      list: [
        "电闪雷鸣，记得先 git commit 再逛帖！",
        "雷雨天不宜出门，宜在悬赏区解解 Bug",
        "风雨交加，还好社区服务器稳稳在线"
      ]
    }
  };

  const els = {
    sky: document.getElementById("weatherSkyWindow"),
    scene: document.getElementById("weatherSkyScene"),
    cityBtn: document.getElementById("weatherCityBtn"),
    cityName: document.getElementById("weatherCityName"),
    cityTray: document.getElementById("weatherCityTray"),
    cityList: document.getElementById("weatherCityList"),
    geoBtn: document.getElementById("weatherGeoBtn"),
    condBadge: document.getElementById("weatherCondBadge"),
    tempNum: document.getElementById("weatherTempNum"),
    metaInline: document.getElementById("weatherMetaInline"),
    dateFull: document.getElementById("weatherDateFull"),
    yearPct: document.getElementById("weatherYearPct"),
    quipBtn: document.getElementById("weatherQuipBtn"),
    quipIcon: document.getElementById("weatherQuipIcon"),
    quipText: document.getElementById("weatherQuipText")
  };

  let currentSky = "sunny";
  let quipIndex = 0;

  function loadSavedCity() {
    try {
      const raw = localStorage.getItem(STORAGE_CITY_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed.name === "string" && Number.isFinite(parsed.lat) && Number.isFinite(parsed.lon)) {
          return parsed;
        }
      }
    } catch (_) {
      // 忽略本地存储异常
    }
    return PRESET_CITIES[0];
  }

  function saveCity(city) {
    try {
      localStorage.setItem(STORAGE_CITY_KEY, JSON.stringify(city));
    } catch (_) {
      // 忽略隐私模式写入失败
    }
  }

  function cacheKeyFor(city) {
    return `${city.lat.toFixed(2)},${city.lon.toFixed(2)}`;
  }

  function readCachedWeather(city) {
    try {
      const raw = localStorage.getItem(STORAGE_CACHE_KEY);
      if (!raw) return null;
      const cache = JSON.parse(raw);
      const entry = cache && cache[cacheKeyFor(city)];
      if (entry && Date.now() - entry.ts < CACHE_TTL_MS) {
        return entry.data;
      }
    } catch (_) {
      // 忽略损坏缓存
    }
    return null;
  }

  function writeCachedWeather(city, data) {
    try {
      const raw = localStorage.getItem(STORAGE_CACHE_KEY);
      const cache = raw ? JSON.parse(raw) : {};
      cache[cacheKeyFor(city)] = { ts: Date.now(), data };
      localStorage.setItem(STORAGE_CACHE_KEY, JSON.stringify(cache));
    } catch (_) {
      // 忽略隐私模式写入失败
    }
  }

  function mapWmoCode(code, isDay) {
    if (code === 0) {
      return isDay ? { label: "晴朗", sky: "sunny" } : { label: "晴夜", sky: "clear-night" };
    }
    if (code === 1 || code === 2) {
      return isDay ? { label: "少云", sky: "sunny" } : { label: "多云夜", sky: "clear-night" };
    }
    if (code === 3) return { label: "多云", sky: "cloudy" };
    if (code === 45 || code === 48) return { label: "有雾", sky: "cloudy" };
    if (code >= 51 && code <= 57) return { label: "毛毛雨", sky: "rainy" };
    if (code === 61 || code === 80) return { label: "小雨", sky: "rainy" };
    if (code === 63 || code === 81) return { label: "中雨", sky: "rainy" };
    if (code === 65 || code === 66 || code === 67 || code === 82) return { label: "大雨", sky: "rainy" };
    if ((code >= 71 && code <= 77) || code === 85 || code === 86) {
      return { label: code === 75 || code === 86 ? "大雪" : "小雪", sky: "snowy" };
    }
    if (code >= 95) return { label: "雷阵雨", sky: "storm" };
    return isDay ? { label: "多云", sky: "cloudy" } : { label: "夜空", sky: "clear-night" };
  }

  function windSpeedToLevel(kmh) {
    const thresholds = [1, 6, 12, 20, 29, 39, 50, 62, 75];
    for (let i = 0; i < thresholds.length; i++) {
      if (kmh < thresholds[i]) return `${i}级`;
    }
    return "9级+";
  }

  function renderDate() {
    const now = new Date();
    const weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
    const yearStart = new Date(now.getFullYear(), 0, 1);
    const nextYear = new Date(now.getFullYear() + 1, 0, 1);
    const pct = Math.min(100, Math.max(1, Math.round(((now - yearStart) / (nextYear - yearStart)) * 100)));

    els.dateFull.textContent = `${now.getMonth() + 1}月${now.getDate()}日 ${weekdays[now.getDay()]}`;
    els.yearPct.textContent = `今年 ${pct}%`;
  }

  // 在 62×62 圆形气象舷窗内绘制微缩纯 CSS 天气景别
  function renderSkyScene(sky) {
    let html = "";
    if (sky === "sunny") {
      html = [
        '<span class="fw-sun"></span>',
        '<span class="fw-cloud" style="width:28px;height:9px;top:38px;left:0;opacity:0.8;animation-duration:10s;animation-delay:-3s;"></span>'
      ].join("");
    } else if (sky === "clear-night") {
      const stars = [[12, 16, 2], [24, 11, 1.8], [46, 20, 1.6], [16, 40, 2], [44, 44, 1.8]];
      html = stars.map(([x, y, s], i) =>
        `<span class="fw-star" style="left:${x}px;top:${y}px;width:${s}px;height:${s}px;animation-delay:${(i * 0.42).toFixed(2)}s;"></span>`
      ).join("") + '<span class="fw-moon"></span>';
    } else if (sky === "cloudy") {
      html = [
        '<span class="fw-cloud" style="width:36px;height:12px;top:22px;left:0;opacity:0.9;animation-duration:9s;animation-delay:-2s;"></span>',
        '<span class="fw-cloud" style="width:28px;height:9px;top:36px;left:0;opacity:0.72;animation-duration:13s;animation-delay:-7s;"></span>'
      ].join("");
    } else if (sky === "rainy" || sky === "storm") {
      const isStorm = sky === "storm";
      const darkCls = isStorm ? " fw-cloud-dark" : "";
      const parts = [
        isStorm ? '<span class="fw-flash"></span>' : "",
        `<span class="fw-cloud${darkCls}" style="width:38px;height:12px;top:14px;left:0;opacity:0.88;animation-duration:8s;animation-delay:-2s;"></span>`
      ];
      const count = isStorm ? 12 : 9;
      for (let i = 0; i < count; i++) {
        const left = 10 + Math.round((i / count) * 84);
        const h = isStorm ? 10 + (i % 3) * 3 : 8 + (i % 3) * 2;
        const dur = (isStorm ? 0.46 : 0.65) + (i % 4) * 0.08;
        const delay = -(i * 0.14);
        parts.push(`<span class="fw-rain" style="left:${left}%;height:${h}px;animation-duration:${dur.toFixed(2)}s;animation-delay:${delay.toFixed(2)}s;"></span>`);
      }
      html = parts.join("");
    } else if (sky === "snowy") {
      const parts = [];
      for (let i = 0; i < 12; i++) {
        const left = 8 + Math.round((i / 12) * 86);
        const size = 2 + (i % 3) * 1.1;
        const dur = 2.4 + (i % 4) * 0.55;
        const delay = -(i * 0.32);
        parts.push(`<span class="fw-snow" style="left:${left}%;width:${size}px;height:${size}px;animation-duration:${dur.toFixed(2)}s;animation-delay:${delay.toFixed(2)}s;"></span>`);
      }
      html = parts.join("");
    }
    els.scene.innerHTML = html;
  }

  function applyQuip(sky, idx, animate = false) {
    const pack = SKY_QUIPS[sky] || SKY_QUIPS.sunny;
    els.quipIcon.textContent = pack.icon;
    els.quipText.textContent = pack.list[idx % pack.list.length];
    if (animate) {
      els.quipText.classList.remove("is-flip");
      void els.quipText.offsetWidth;
      els.quipText.classList.add("is-flip");
    }
  }

  function applyWeatherView(data) {
    const mapped = mapWmoCode(data.code, data.isDay);
    currentSky = mapped.sky;
    quipIndex = new Date().getDate() % (SKY_QUIPS[currentSky]?.list.length || 1);

    els.sky.setAttribute("data-sky", currentSky);
    els.condBadge.textContent = mapped.label;
    els.tempNum.textContent = String(Math.round(data.temp));

    const extras = [];
    if (Number.isFinite(data.minTemp) && Number.isFinite(data.maxTemp)) {
      extras.push(`${Math.round(data.minTemp)}~${Math.round(data.maxTemp)}°`);
    }
    if (Number.isFinite(data.humidity)) {
      extras.push(`${Math.round(data.humidity)}%`);
    } else if (Number.isFinite(data.windSpeed)) {
      extras.push(windSpeedToLevel(data.windSpeed));
    }
    els.metaInline.textContent = extras.join(" · ");

    renderSkyScene(currentSky);
    applyQuip(currentSky, quipIndex, false);
  }

  function applyFallbackView() {
    const hour = new Date().getHours();
    const isDay = hour >= 6 && hour < 19;
    currentSky = isDay ? "sunny" : "clear-night";
    quipIndex = 0;

    els.sky.setAttribute("data-sky", currentSky);
    els.condBadge.textContent = isDay ? "日间" : "夜间";
    els.tempNum.textContent = "--";
    els.metaInline.textContent = "";
    renderSkyScene(currentSky);
    applyQuip(currentSky, 0, false);
  }

  async function fetchLiveWeather(city) {
    const cached = readCachedWeather(city);
    if (cached) {
      applyWeatherView(cached);
      return;
    }

    els.condBadge.textContent = "更新中";
    const url = `https://api.open-meteo.com/v1/forecast?latitude=${encodeURIComponent(city.lat)}&longitude=${encodeURIComponent(city.lon)}&current=temperature_2m,relative_humidity_2m,weather_code,wind_speed_10m,is_day&daily=temperature_2m_max,temperature_2m_min&timezone=auto&forecast_days=1`;

    try {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 6000);
      const res = await fetch(url, { signal: controller.signal });
      clearTimeout(timer);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const json = await res.json();
      const cur = json && json.current;
      if (!cur || !Number.isFinite(cur.temperature_2m)) {
        throw new Error("invalid payload");
      }
      const data = {
        temp: cur.temperature_2m,
        humidity: cur.relative_humidity_2m,
        code: cur.weather_code,
        windSpeed: cur.wind_speed_10m,
        isDay: cur.is_day === 1,
        minTemp: json.daily && Array.isArray(json.daily.temperature_2m_min) ? json.daily.temperature_2m_min[0] : NaN,
        maxTemp: json.daily && Array.isArray(json.daily.temperature_2m_max) ? json.daily.temperature_2m_max[0] : NaN
      };
      writeCachedWeather(city, data);
      applyWeatherView(data);
    } catch (_) {
      applyFallbackView();
    }
  }

  function renderCityOptions(activeName) {
    els.cityList.innerHTML = PRESET_CITIES.map(c =>
      `<button type="button" class="fw-city-opt${c.name === activeName ? " is-active" : ""}" data-city="${c.name}">${c.name}</button>`
    ).join("");
  }

  function setTrayOpen(open) {
    els.cityTray.hidden = !open;
    els.cityBtn.setAttribute("aria-expanded", open ? "true" : "false");
  }

  function selectCity(city) {
    saveCity(city);
    els.cityName.textContent = city.name;
    renderCityOptions(city.name);
    setTrayOpen(false);
    fetchLiveWeather(city);
  }

  // 点击圆形舷窗：弹性轻颤 + 切换气象短签
  els.sky.addEventListener("click", () => {
    els.sky.classList.remove("is-booped");
    void els.sky.offsetWidth;
    els.sky.classList.add("is-booped");
    quipIndex += 1;
    applyQuip(currentSky, quipIndex, true);
  });

  els.quipBtn.addEventListener("click", () => {
    quipIndex += 1;
    applyQuip(currentSky, quipIndex, true);
  });

  els.cityBtn.addEventListener("click", () => {
    setTrayOpen(els.cityTray.hidden);
  });

  els.cityList.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-city]");
    if (!btn) return;
    const found = PRESET_CITIES.find(c => c.name === btn.dataset.city);
    if (found) selectCity(found);
  });

  els.geoBtn.addEventListener("click", () => {
    if (!navigator.geolocation) {
      els.geoBtn.textContent = "当前浏览器不支持定位";
      return;
    }
    const orig = els.geoBtn.innerHTML;
    els.geoBtn.disabled = true;
    els.geoBtn.textContent = "正在获取定位…";
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        els.geoBtn.disabled = false;
        els.geoBtn.innerHTML = orig;
        selectCity({
          name: "本地",
          lat: pos.coords.latitude,
          lon: pos.coords.longitude
        });
      },
      () => {
        els.geoBtn.disabled = false;
        els.geoBtn.textContent = "定位失败，请手动选择";
        setTimeout(() => { els.geoBtn.innerHTML = orig; }, 2200);
      },
      { timeout: 6000, maximumAge: 600000 }
    );
  });

  renderDate();
  const initialCity = loadSavedCity();
  els.cityName.textContent = initialCity.name;
  renderCityOptions(initialCity.name);
  fetchLiveWeather(initialCity);
})();
