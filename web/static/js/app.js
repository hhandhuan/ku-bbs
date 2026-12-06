(() => {
  "use strict";

  const csrfToken = document.querySelector('meta[name="csrf-token"]')?.content || "";
  const FLASH_KEY = "kubbs_client_flash_tip";
  const escHTML = (s) => String(s || "").replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));

  const TIP_ICONS = {
    success: "bi-check-circle-fill",
    error: "bi-x-circle-fill",
    warning: "bi-exclamation-triangle-fill",
    info: "bi-info-circle-fill",
  };

  function showToast(message, type = "info") {
    const el = document.getElementById("forumTipToast");
    if (!el || !message) return;
    const safeType = TIP_ICONS[type] ? type : "info";
    el.classList.remove("tip-success", "tip-error", "tip-warning", "tip-info");
    el.classList.add(`tip-${safeType}`);

    const icon = document.getElementById("forumTipIcon");
    if (icon) icon.className = `bi ${TIP_ICONS[safeType]} fs-6 flex-shrink-0`;
    document.getElementById("forumTipBody").textContent = message;
    bootstrap.Toast.getOrCreateInstance(el, { delay: 2800 }).show();
  }

  function flashTip(message, type = "success") {
    sessionStorage.setItem(FLASH_KEY, JSON.stringify({ message, type }));
  }

  window.ForumTip = { show: showToast, flash: flashTip };

  // Auto-display server FlashTip or client redirect flash tip on page load
  (() => {
    const el = document.getElementById("forumTipToast");
    const serverMsg = el?.dataset.flashMsg?.trim();
    if (serverMsg) {
      showToast(serverMsg, el.dataset.flashType || "info");
      return;
    }
    try {
      const raw = sessionStorage.getItem(FLASH_KEY);
      if (raw) {
        sessionStorage.removeItem(FLASH_KEY);
        const parsed = JSON.parse(raw);
        if (parsed?.message) showToast(parsed.message, parsed.type || "success");
      }
    } catch {
      sessionStorage.removeItem(FLASH_KEY);
    }
  })();

  async function apiFetch(url, method = "POST", body = null) {
    const opts = {
      method,
      headers: {
        "Content-Type": "application/json",
        "X-CSRF-Token": csrfToken,
      },
    };
    if (body !== null) {
      opts.body = JSON.stringify(body);
    }
    const resp = await fetch(url, opts);
    const json = await resp.json().catch(() => ({ code: resp.status, message: "请求异常" }));
    if (!resp.ok || json.code !== 0) {
      if (resp.status === 401) {
        showToast("请先登录后再进行操作", "warning");
        setTimeout(() => {
          window.location.href = `/auth?redirect=${encodeURIComponent(window.location.pathname + window.location.search)}`;
        }, 600);
      } else {
        showToast(json.message || "操作失败", "error");
      }
      const err = new Error(json.message || "request failed");
      err.payload = json;
      throw err;
    }
    return json.data;
  }

  // Theme toggle (syncs to server cookie so SSR has zero flash)
  document.querySelectorAll(".js-theme-toggle").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const current = document.documentElement.getAttribute("data-bs-theme") === "dark" ? "dark" : "light";
      const next = current === "dark" ? "light" : "dark";
      document.documentElement.setAttribute("data-bs-theme", next);
      try {
        await apiFetch("/api/v1/theme", "POST", { theme: next });
        showToast(next === "dark" ? "已切换至黑夜模式" : "已切换至白天模式");
        document.querySelectorAll(".js-theme-toggle").forEach((b) => {
          b.innerHTML = next === "dark" ? '<i class="bi bi-sun-fill text-warning"></i>' : '<i class="bi bi-moon-stars"></i>';
        });
        if (!document.getElementById("pageRegisterForm")?.classList.contains("d-none")) {
          refreshCaptcha("reg", true);
        } else if (document.getElementById("loginCaptchaBlock") && !document.getElementById("loginCaptchaBlock").classList.contains("d-none")) {
          refreshCaptcha("login", true);
        }
      } catch {
        // handled
      }
    });
  });

  // Logout
  document.getElementById("shellLogoutBtn")?.addEventListener("click", async () => {
    await apiFetch("/api/v1/auth/logout", "POST");
    flashTip("已安全退出登录", "info");
    window.location.reload();
  });

  // Dismiss ad for current session
  document.querySelectorAll(".js-ad-container").forEach((box) => {
    const key = box.dataset.adKey;
    if (key && sessionStorage.getItem(`kubbs_ad_closed_${key}`) === "1") {
      box.remove();
      return;
    }
    box.querySelector(".js-close-ad")?.addEventListener("click", () => {
      if (key) sessionStorage.setItem(`kubbs_ad_closed_${key}`, "1");
      box.remove();
    });
  });

  // Back to top
  const backBtn = document.getElementById("forumBackTop");
  if (backBtn) {
    window.addEventListener("scroll", () => backBtn.classList.toggle("show", window.scrollY > 320), { passive: true });
    backBtn.addEventListener("click", () => window.scrollTo({ top: 0, behavior: "smooth" }));
  }

  // Daily check-in (with consecutive streak & 7-day bonus)
  document.getElementById("btnCheckin")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    const reward = Number(btn.dataset.reward || 5);
    try {
      const data = await apiFetch("/api/v1/checkin", "POST");
      btn.disabled = true;
      btn.innerHTML = `<i class="bi bi-check2-circle text-success me-1"></i> 今日已签到 (+${reward} 铜币)`;
      const hint = document.getElementById("checkinHint");
      if (hint) {
        const streakPart = data.streak ? ` · 已连签 <strong>${data.streak}</strong> 天` : "";
        hint.innerHTML = `今日已有 <strong>${data.checkin_count}</strong> 人打卡${streakPart} · 余额 ${data.balance} 铜币`;
      }
      if (data.bonus > 0) {
        showToast(`连续签到 ${data.streak} 天！获得 +${reward} 铜币及额外连签奖励 +${data.bonus} 铜币`, "success");
      } else {
        showToast(`签到成功！已连签 ${data.streak || 1} 天，获得 +${reward} 铜币`, "success");
      }
    } catch {
      // handled
    }
  });

  // Board follow toggle
  document.addEventListener("click", async (e) => {
    const followBtn = e.target.closest(".js-follow-board");
    if (followBtn) {
      const slug = followBtn.dataset.slug;
      try {
        const data = await apiFetch(`/api/v1/boards/${encodeURIComponent(slug)}/follow`, "POST");
        followBtn.className = `btn btn-sm ${data.followed ? "forum-btn-primary" : "forum-btn-ghost"} js-follow-board`;
        followBtn.innerHTML = data.followed ? '<i class="bi bi-check2 me-1"></i>已关注' : '<i class="bi bi-plus me-1"></i>关注版块';
        showToast(data.followed ? "已关注该版块" : "已取消关注");
      } catch {
        // handled
      }
    }
  });

  // Thread actions: like, bookmark, share, tip
  document.getElementById("btnLikeThread")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    const id = btn.dataset.threadId;
    try {
      const data = await apiFetch(`/api/v1/threads/${id}/like`, "POST");
      btn.className = `btn btn-sm ${data.liked ? "forum-btn-primary" : "forum-btn-ghost"}`;
      document.getElementById("threadLikeCount").textContent = data.count;
      showToast(data.liked ? "已点赞该主题" : "已取消点赞");
    } catch {
      // handled
    }
  });

  document.getElementById("btnBookmarkThread")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    const id = btn.dataset.threadId;
    try {
      const data = await apiFetch(`/api/v1/threads/${id}/bookmark`, "POST");
      btn.className = `btn btn-sm ${data.bookmarked ? "forum-btn-primary" : "forum-btn-ghost"}`;
      btn.innerHTML = data.bookmarked ? '<i class="bi bi-bookmark-fill me-1"></i>已收藏' : '<i class="bi bi-bookmark me-1"></i>收藏';
      showToast(data.bookmarked ? "已加入收藏" : "已取消收藏");
    } catch {
      // handled
    }
  });

  document.getElementById("btnShareThread")?.addEventListener("click", () => {
    navigator.clipboard?.writeText(window.location.href).catch(() => {});
    showToast("帖子链接已复制");
  });

  document.querySelectorAll(".js-tip-thread").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const id = btn.dataset.threadId;
      const amount = Number(btn.dataset.amount);
      try {
        const data = await apiFetch(`/api/v1/threads/${id}/tip`, "POST", { amount });
        document.getElementById("threadTipCount").textContent = data.tips_total;
        showToast(`打赏成功！剩余 ${data.balance} 铜币`, "success");
      } catch {
        // handled
      }
    });
  });

  // Unlock coin-gated hidden content block & jump-to-reply shortcut
  document.addEventListener("click", async (e) => {
    const unlockBtn = e.target.closest(".js-unlock-thread");
    if (unlockBtn) {
      const threadId = unlockBtn.dataset.threadId;
      const coins = Number(unlockBtn.dataset.coins || 10);
      const ok = await showConfirmModal({
        title: "解锁隐藏内容",
        message: `确认支付 ${coins} 铜币解锁本帖隐藏内容吗？支付的铜币将全额转入作者账户。`,
        confirmText: `支付 ${coins} 铜币解锁`,
        danger: false,
      });
      if (!ok) return;
      unlockBtn.disabled = true;
      try {
        const data = await apiFetch(`/api/v1/threads/${threadId}/unlock`, "POST");
        flashTip(`解锁成功！已扣除 ${data.spent} 铜币，剩余 ${data.balance} 铜币`, "success");
        window.location.reload();
      } catch {
        unlockBtn.disabled = false;
      }
      return;
    }

    const jumpReply = e.target.closest(".js-jump-reply");
    if (jumpReply) {
      e.preventDefault();
      document.getElementById("replyBox")?.scrollIntoView({ behavior: "smooth" });
      setTimeout(() => document.getElementById("replyTextarea")?.focus(), 220);
      return;
    }

    const frontModBtn = e.target.closest(".js-front-mod-thread");
    if (frontModBtn) {
      const id = frontModBtn.dataset.id;
      const action = frontModBtn.dataset.action;
      const targetSlug = frontModBtn.dataset.targetSlug || "";
      if (action === "delete") {
        const ok = await showConfirmModal({
          title: "确认下架删除主题",
          message: `确定要移除主题《${frontModBtn.dataset.title || id}》吗？若有未结算悬赏将自动退还作者，操作将写入审计日志。`,
          confirmText: "确认移除",
          danger: true,
        });
        if (!ok) return;
      } else if (action === "move_board") {
        const ok = await showConfirmModal({
          title: "确认移动版块",
          message: `确定要将本帖移动至版块「${frontModBtn.dataset.targetName || targetSlug}」吗？`,
          confirmText: "确认移动",
          danger: false,
        });
        if (!ok) return;
      }
      try {
        const data = await apiFetch(`/api/v1/threads/${id}/moderate`, "POST", {
          action,
          target_board_slug: targetSlug,
        });
        if (action === "delete") {
          flashTip("主题已移除并归入回收站", "success");
          window.location.href = data?.board_slug ? `/b/${data.board_slug}` : "/";
        } else {
          flashTip("版务操作已生效", "success");
          window.location.reload();
        }
      } catch {}
      return;
    }

    const frontModReplyBtn = e.target.closest(".js-front-mod-reply");
    if (frontModReplyBtn) {
      const replyId = frontModReplyBtn.dataset.replyId;
      const floor = frontModReplyBtn.dataset.floor || "";
      const ok = await showConfirmModal({
        title: "确认移除违规楼层",
        message: `确定要移除 #${floor}楼 的回复内容吗？操作将通知发言者并记入审计日志。`,
        confirmText: "确认移除",
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/replies/${replyId}/moderate`, "POST");
        flashTip(`已移除 #${floor}楼 回复`, "success");
        window.location.reload();
      } catch {}
    }
  });

  // Reply floor actions: like, tip, quote
  let activeQuoteReplyId = null;
  document.addEventListener("click", async (e) => {
    const likeReply = e.target.closest(".js-like-reply");
    if (likeReply) {
      const id = likeReply.dataset.replyId;
      try {
        const data = await apiFetch(`/api/v1/replies/${id}/like`, "POST");
        likeReply.className = `btn btn-link btn-sm p-0 text-decoration-none ${data.liked ? "text-primary fw-semibold" : "text-muted"} js-like-reply`;
        likeReply.innerHTML = `<i class="bi ${data.liked ? "bi-hand-thumbs-up-fill" : "bi-hand-thumbs-up"} me-1"></i>赞 (${data.count})`;
      } catch {
        // handled
      }
      return;
    }

    const tipReply = e.target.closest(".js-tip-reply");
    if (tipReply) {
      const id = tipReply.dataset.replyId;
      try {
        const data = await apiFetch(`/api/v1/replies/${id}/tip`, "POST");
        tipReply.innerHTML = `<i class="bi bi-coin text-warning me-1"></i>打赏 5 铜币 (${data.tips_total})`;
        showToast(`已打赏该楼层 5 铜币，剩余 ${data.balance} 铜币`, "success");
      } catch {
        // handled
      }
      return;
    }

    const quoteBtn = e.target.closest(".js-quote-reply");
    if (quoteBtn) {
      activeQuoteReplyId = Number(quoteBtn.dataset.replyId);
      const box = document.getElementById("replyQuotePreview");
      if (box) {
        box.classList.remove("d-none");
        box.classList.add("d-flex");
        document.getElementById("replyQuoteText").textContent = `正在回复 ${quoteBtn.dataset.author} (#${quoteBtn.dataset.floor}楼)`;
      }
      document.getElementById("replyTextarea")?.focus();
      document.getElementById("replyBox")?.scrollIntoView({ behavior: "smooth" });
    }
  });

  document.getElementById("btnClearQuote")?.addEventListener("click", () => {
    activeQuoteReplyId = null;
    document.getElementById("replyQuotePreview")?.classList.add("d-none");
  });

  // Submit reply
  document.getElementById("replyForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const threadId = form.dataset.threadId;
    const content = document.getElementById("replyTextarea").value.trim();
    if (!content) return;
    try {
      const data = await apiFetch(`/api/v1/threads/${threadId}/replies`, "POST", {
        content,
        quote_reply_id: activeQuoteReplyId,
      });
      localStorage.removeItem(`kubbs_draft_reply_${threadId}`);
      flashTip("回复发表成功！", "success");
      const floorNum = data?.reply?.floor_num;
      const curSort = new URLSearchParams(window.location.search).get("sort") || "asc";
      const nextSort = curSort === "desc" ? "desc" : "asc";
      if (floorNum) {
        window.location.href = `/t/${threadId}?sort=${nextSort}&floor=${floorNum}#floor-${floorNum}`;
      } else {
        window.location.href = `/t/${threadId}?sort=${nextSort}&page=last#replies`;
      }
    } catch {
      // handled
    }
  });

  // Poll builder on new_post page
  document.getElementById("togglePollBuilder")?.addEventListener("change", (e) => {
    document.getElementById("pollBuilderBox")?.classList.toggle("d-none", !e.target.checked);
  });

  document.getElementById("btnAddPollOption")?.addEventListener("click", () => {
    const list = document.getElementById("pollOptionsList");
    if (!list) return;
    const count = list.querySelectorAll(".js-poll-opt").length;
    if (count >= 6) {
      showToast("最多支持添加 6 个投票选项", "warning");
      return;
    }
    const input = document.createElement("input");
    input.type = "text";
    input.className = "form-control form-control-sm js-poll-opt";
    input.placeholder = `选项 ${count + 1}`;
    input.maxLength = 80;
    list.appendChild(input);
  });

  // Poll voting on thread detail page
  document.getElementById("pollVoteForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const pollId = form.dataset.pollId;
    const checked = Array.from(form.querySelectorAll('input[name="poll_option"]:checked')).map((el) => Number(el.value));
    if (checked.length === 0) {
      showToast("请至少选择一个投票选项", "warning");
      return;
    }
    try {
      await apiFetch(`/api/v1/polls/${pollId}/vote`, "POST", { option_ids: checked });
      flashTip("投票成功！已为你展示实时统计结果", "success");
      window.location.reload();
    } catch {
      // handled
    }
  });

  // Create / Edit post form
  document.getElementById("postEditorForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const editId = form.dataset.editId;
    const payload = {
      board_slug: document.getElementById("editorBoard").value,
      title: document.getElementById("editorTitle").value.trim(),
      tags: document.getElementById("editorTags").value.trim(),
      content: document.getElementById("editorContent").value.trim(),
      bounty_coins: Number(document.getElementById("editorBounty")?.value || 0),
    };
    const pollEnabled = document.getElementById("togglePollBuilder")?.checked;
    if (!editId && pollEnabled) {
      const pollTitle = document.getElementById("pollTitleInput")?.value.trim() || "";
      const pollOptions = Array.from(document.querySelectorAll(".js-poll-opt"))
        .map((el) => el.value.trim())
        .filter(Boolean);
      if (!pollTitle || pollOptions.length < 2) {
        showToast("已开启投票，请填写投票问题并至少填写 2 个选项", "warning");
        return;
      }
      payload.poll = {
        title: pollTitle,
        is_multiple: document.getElementById("pollMultipleSelect")?.value === "1",
        expire_days: Number(document.getElementById("pollExpireSelect")?.value || 7),
        options: pollOptions,
      };
    }
    try {
      const data = editId
        ? await apiFetch(`/api/v1/threads/${editId}`, "PUT", payload)
        : await apiFetch("/api/v1/threads", "POST", payload);
      if (!editId) localStorage.removeItem("kubbs_draft_new_post");
      flashTip(editId ? "主题修改已保存" : "主题发布成功！", "success");
      window.location.href = `/t/${data.id}`;
    } catch {
      // handled
    }
  });

  // Shop actions
  const customRoleInputEl = document.getElementById("customRoleInput");
  const shopRolePreviewTextEl = document.getElementById("shopRolePreviewText");
  if (customRoleInputEl && shopRolePreviewTextEl) {
    const defaultRoleTitle = shopRolePreviewTextEl.dataset.default || shopRolePreviewTextEl.textContent || "";
    customRoleInputEl.addEventListener("input", () => {
      const v = customRoleInputEl.value.trim();
      shopRolePreviewTextEl.textContent = v || defaultRoleTitle;
    });
  }

  document.getElementById("btnBuyRole")?.addEventListener("click", async () => {
    const role = document.getElementById("customRoleInput").value.trim();
    if (!role) return;
    try {
      await apiFetch("/api/v1/shop/custom-role", "POST", { role_title: role });
      flashTip("自定义头衔更换成功！", "success");
      window.location.reload();
    } catch {}
  });

  document.getElementById("btnBuyInvite")?.addEventListener("click", async () => {
    try {
      const data = await apiFetch("/api/v1/shop/invite-code", "POST");
      flashTip(`邀请码已生成：${data.code}`, "success");
      window.location.reload();
    } catch {}
  });

  document.addEventListener("click", (e) => {
    const chip = e.target.closest(".js-copy-invite");
    if (!chip) return;
    const code = chip.dataset.code || "";
    if (!code) return;
    navigator.clipboard?.writeText(code).then(() => {
      flashTip(`邀请码已复制：${code}`, "success");
    }).catch(() => {});
  });

  // Avatar picker & Profile settings (tabbed workspace + live card sync + honor/role actions)
  document.querySelectorAll("#avatarPickerGrid .forum-avatar-pick").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll("#avatarPickerGrid .forum-avatar-pick").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      const hidden = document.getElementById("setAvatar");
      if (hidden) hidden.value = btn.dataset.avatar;
      const previewImg = document.getElementById("settingsPreviewAvatar");
      if (previewImg && btn.dataset.avatar) previewImg.src = btn.dataset.avatar;
    });
  });

  const bindCharCounter = (inputId, counterId, onChange) => {
    const el = document.getElementById(inputId);
    const counter = document.getElementById(counterId);
    if (!el || !counter) return;
    const sync = () => {
      counter.textContent = `${el.value.length} / ${el.maxLength || 255}`;
      if (onChange) onChange(el.value);
    };
    el.addEventListener("input", sync);
    sync();
  };
  bindCharCounter("setBio", "bioCharCount", (val) => {
    const previewBio = document.getElementById("settingsPreviewBio");
    if (previewBio) {
      previewBio.textContent = val.trim() || "暂未填写个人简介";
    }
  });
  bindCharCounter("setSig", "sigCharCount", (val) => {
    const previewSig = document.getElementById("settingsPreviewSig");
    if (previewSig) {
      previewSig.textContent = val.trim() ? `—— ${val.trim()}` : "—— 暂未设置帖尾签名";
    }
  });

  // 账号设置页：分栏切换与 URL Hash 状态记忆
  (() => {
    const tabBar = document.getElementById("userSettingsTabs");
    if (!tabBar) return;
    const STORAGE_KEY = "kubbs_user_settings_tab";
    const tabBtns = Array.from(tabBar.querySelectorAll(".js-settings-tab-btn"));
    const panes = Array.from(document.querySelectorAll(".js-settings-pane"));

    let curTab = sessionStorage.getItem(STORAGE_KEY) || "profile";
    if (window.location.hash.startsWith("#tab-")) {
      curTab = window.location.hash.slice(5);
    }
    if (!panes.some((p) => p.dataset.pane === curTab)) {
      curTab = "profile";
    }

    const activateSettingsTab = (tabName) => {
      curTab = tabName;
      sessionStorage.setItem(STORAGE_KEY, tabName);
      if (history.replaceState) {
        history.replaceState(null, "", `#tab-${tabName}`);
      }
      tabBtns.forEach((b) => {
        const active = b.dataset.tab === tabName;
        b.classList.toggle("active", active);
        b.setAttribute("aria-selected", active ? "true" : "false");
      });
      panes.forEach((p) => p.classList.toggle("d-none", p.dataset.pane !== tabName));
    };

    tabBtns.forEach((btn) => btn.addEventListener("click", () => activateSettingsTab(btn.dataset.tab)));
    activateSettingsTab(curTab);

    // 荣耀展台内：展开/收起头衔定制抽屉 + 实时预览与兑换
    const roleDrawer = document.getElementById("honorRoleDrawer");
    const roleInput = document.getElementById("settingsCustomRoleInput");
    const rolePreview = document.getElementById("settingsRolePreviewText");
    document.getElementById("btnToggleRoleEditor")?.addEventListener("click", () => {
      if (!roleDrawer) return;
      const hidden = roleDrawer.classList.toggle("d-none");
      if (!hidden) roleInput?.focus();
    });
    if (roleInput && rolePreview) {
      const defRole = rolePreview.dataset.default || rolePreview.textContent || "";
      roleInput.addEventListener("input", () => {
        rolePreview.textContent = roleInput.value.trim() || defRole;
      });
    }
    document.getElementById("btnSettingsBuyRole")?.addEventListener("click", async (e) => {
      const role = roleInput?.value.trim() || "";
      if (!role) {
        showToast("请先输入想要更换的新头衔", "warning");
        roleInput?.focus();
        return;
      }
      const price = Number(e.currentTarget.dataset.price || 0);
      if (price > 0) {
        const ok = await showConfirmModal({
          title: "确认更换专属头衔",
          message: `确定消耗 ${price} 铜币将身份头衔更换为「${role}」吗？`,
          confirmText: `消耗 ${price} 铜币更换`,
          danger: false,
        });
        if (!ok) return;
      }
      try {
        await apiFetch("/api/v1/shop/custom-role", "POST", { role_title: role });
        flashTip(`专属头衔已更新为「${role}」`, "success");
        window.location.reload();
      } catch {}
    });

    // 账号设置内：成就列表筛选（全部 / 已解锁 / 未达成）
    document.querySelectorAll("#settingsAchFilterGroup .js-settings-ach-filter").forEach((btn) => {
      btn.addEventListener("click", () => {
        const filter = btn.dataset.filter || "all";
        document.querySelectorAll("#settingsAchFilterGroup .js-settings-ach-filter").forEach((b) => b.classList.toggle("active", b === btn));
        document.querySelectorAll("#settingsAchGrid .js-settings-ach-col").forEach((col) => {
          col.classList.toggle("d-none", filter !== "all" && col.dataset.state !== filter);
        });
      });
    });
  })();

  async function submitProfileFields(toastMsg) {
    await apiFetch("/api/v1/profile", "PUT", {
      avatar: document.getElementById("setAvatar")?.value || "",
      bio: document.getElementById("setBio")?.value || "",
      signature: document.getElementById("setSig")?.value || "",
    });
    flashTip(toastMsg, "success");
    window.location.reload();
  }

  document.getElementById("profileSettingsForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await submitProfileFields("个人资料已保存");
    } catch {}
  });

  document.getElementById("btnSavePresetAvatar")?.addEventListener("click", async () => {
    try {
      await submitProfileFields("内置头像已应用生效");
    } catch {}
  });

  // Image upload for post editor & reply box (toolbar click + Ctrl+V paste + drag-and-drop)
  const ALLOWED_EDITOR_IMAGE_TYPES = new Set(["image/jpeg", "image/png", "image/gif", "image/webp"]);
  const sharedFileInput = document.createElement("input");
  sharedFileInput.type = "file";
  sharedFileInput.accept = "image/jpeg,image/png,image/gif,image/webp";
  sharedFileInput.multiple = true;
  sharedFileInput.className = "d-none";
  document.body.appendChild(sharedFileInput);

  async function uploadEditorImageFile(file, textarea) {
    if (!file || !textarea) return;
    if (file.type && !ALLOWED_EDITOR_IMAGE_TYPES.has(file.type)) {
      showToast("仅支持 JPG / PNG / GIF / WebP 格式图片", "warning");
      return;
    }
    const maxPostMB = Number(document.body.dataset.maxPostMb || 5);
    if (file.size > maxPostMB * 1024 * 1024) {
      showToast(`单张图片不能超过 ${maxPostMB}MB`, "warning");
      return;
    }

    const token = `![正在上传图片 ${Math.random().toString(36).slice(2, 7)}...]()`;
    const start = textarea.selectionStart ?? textarea.value.length;
    const end = textarea.selectionEnd ?? textarea.value.length;
    const lead = start > 0 && textarea.value[start - 1] !== "\n" ? "\n" : "";
    const inserted = `${lead}${token}\n`;
    textarea.setRangeText(inserted, start, end, "end");
    textarea.dispatchEvent(new Event("input", { bubbles: true }));

    const replacePlaceholder = (replacement) => {
      const idx = textarea.value.indexOf(token);
      if (idx === -1) {
        if (replacement) {
          textarea.setRangeText(`\n${replacement}\n`, textarea.value.length, textarea.value.length, "end");
        }
      } else {
        textarea.setRangeText(replacement, idx, idx + token.length, "end");
      }
      textarea.dispatchEvent(new Event("input", { bubbles: true }));
    };

    const formData = new FormData();
    const uploadFile = file.name ? file : new File([file], `paste-${Date.now()}.png`, { type: file.type || "image/png" });
    formData.append("file", uploadFile);

    try {
      const resp = await fetch("/api/v1/upload/image", {
        method: "POST",
        headers: { "X-CSRF-Token": csrfToken },
        body: formData,
      });
      const json = await resp.json().catch(() => ({ code: resp.status, message: "上传失败" }));
      if (!resp.ok || json.code !== 0) {
        replacePlaceholder("");
        showToast(json.message || "图片上传失败", "error");
        return;
      }
      replacePlaceholder(`![图片](${json.data.url})`);
      textarea.focus();
      showToast("图片上传成功，已插入正文", "success");
    } catch {
      replacePlaceholder("");
      showToast("图片上传失败，请稍后重试", "error");
    }
  }

  let activeUploadTargetId = null;
  document.addEventListener("click", (e) => {
    const btn = e.target.closest(".js-upload-image-btn");
    if (!btn) return;
    activeUploadTargetId = btn.dataset.target;
    sharedFileInput.value = "";
    sharedFileInput.click();
  });

  sharedFileInput.addEventListener("change", async () => {
    const files = Array.from(sharedFileInput.files || []);
    const textarea = activeUploadTargetId ? document.getElementById(activeUploadTargetId) : null;
    if (!files.length || !textarea) return;
    for (const file of files) {
      await uploadEditorImageFile(file, textarea);
    }
  });

  document.addEventListener("paste", async (e) => {
    const textarea = e.target?.closest?.(".js-md-editor");
    if (!textarea || !e.clipboardData?.items) return;
    const imgFiles = [];
    for (const item of e.clipboardData.items) {
      if (item.kind === "file" && item.type.startsWith("image/")) {
        const f = item.getAsFile();
        if (f) imgFiles.push(f);
      }
    }
    if (!imgFiles.length) return;
    e.preventDefault();
    for (const file of imgFiles) {
      await uploadEditorImageFile(file, textarea);
    }
  });

  document.addEventListener("dragover", (e) => {
    const textarea = e.target?.closest?.(".js-md-editor");
    if (!textarea || !e.dataTransfer?.types?.includes("Files")) return;
    e.preventDefault();
    textarea.classList.add("is-dragover");
  });

  document.addEventListener("dragleave", (e) => {
    const textarea = e.target?.closest?.(".js-md-editor");
    if (!textarea) return;
    textarea.classList.remove("is-dragover");
  });

  document.addEventListener("drop", async (e) => {
    const textarea = e.target?.closest?.(".js-md-editor");
    if (!textarea) return;
    textarea.classList.remove("is-dragover");
    const files = Array.from(e.dataTransfer?.files || []).filter((f) => f.type.startsWith("image/"));
    if (!files.length) return;
    e.preventDefault();
    for (const file of files) {
      await uploadEditorImageFile(file, textarea);
    }
  });

  // Notifications & Direct messages
  document.getElementById("btnMarkAllRead")?.addEventListener("click", async () => {
    try {
      await apiFetch("/api/v1/notifications/read-all", "POST");
      flashTip("所有通知已标记已读", "success");
      window.location.reload();
    } catch {}
  });

  document.addEventListener("click", async (e) => {
    const btn = e.target.closest(".js-mark-one-read");
    if (!btn) return;
    const id = Number(btn.dataset.id);
    const isBroadcast = btn.dataset.broadcast === "1";
    btn.disabled = true;
    try {
      const data = await apiFetch("/api/v1/notifications/read", "POST", {
        id,
        is_broadcast: isBroadcast,
      });
      const item = btn.closest(".forum-notify-item");
      item?.classList.remove("unread");
      item?.querySelector(".js-unread-badge")?.remove();
      btn.remove();
      const dot = document.querySelector(".forum-unread-dot");
      if (dot) {
        if (data && data.unread_count > 0) {
          dot.textContent = String(data.unread_count);
        } else {
          dot.remove();
        }
      }
      showToast("已标记为已读", "success");
    } catch {
      btn.disabled = false;
    }
  });

  document.getElementById("dmForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const content = document.getElementById("dmInput").value.trim();
    if (!content) return;
    try {
      await apiFetch("/api/v1/messages", "POST", {
        peer: form.dataset.peer,
        content,
      });
      flashTip("私信已发送", "success");
      window.location.reload();
    } catch {}
  });

  // Auth page forms & adaptive PNG / animated GIF captcha
  async function refreshCaptcha(prefix, force = false) {
    const block = document.getElementById(`${prefix}CaptchaBlock`);
    const label = document.getElementById(`${prefix}CaptchaLabel`);
    const img = document.getElementById(`${prefix}CaptchaImg`);
    const idInput = document.getElementById(`${prefix}CaptchaId`);
    const ansInput = document.getElementById(`${prefix}CaptchaInput`);
    if (!img || !idInput) return;

    const scene = prefix === "login" ? "login" : "register";
    const url = `/api/v1/captcha?scene=${scene}${force ? "&force=1" : ""}`;
    try {
      const resp = await fetch(url);
      const json = await resp.json();
      if (resp.ok && json.code === 0 && json.data) {
        if (json.data.required === false && prefix === "login") {
          block?.classList.add("d-none");
          if (ansInput) {
            ansInput.required = false;
            ansInput.value = "";
          }
          idInput.value = "";
          return;
        }
        block?.classList.remove("d-none");
        idInput.value = json.data.id || "";
        img.src = json.data.image_uri || json.data.svg_data_uri || "";
        if (ansInput) {
          ansInput.required = true;
          ansInput.value = "";
          const isMath = json.data.actual_type === "math";
          ansInput.inputMode = isMath ? "numeric" : "text";
          ansInput.placeholder = isMath ? "请输入计算结果" : "请输入图中字符（不区分大小写）";
          if (label) {
            label.textContent = isMath ? "算术验证码" : "图形验证码";
          }
        }
      }
    } catch {}
  }

  const initLoginCaptchaBlock = document.getElementById("loginCaptchaBlock");
  if (initLoginCaptchaBlock && !initLoginCaptchaBlock.classList.contains("d-none")) {
    refreshCaptcha("login", true);
  }

  document.querySelectorAll(".js-refresh-captcha").forEach((img) => {
    img.addEventListener("click", () => refreshCaptcha(img.dataset.prefix, true));
  });

  document.querySelectorAll("#authTabs .nav-link").forEach((btn) => {
    btn.addEventListener("click", () => {
      const isLogin = btn.dataset.mode === "login";
      document.querySelectorAll("#authTabs .nav-link").forEach((b) => b.classList.toggle("active", b === btn));
      document.getElementById("pageLoginForm")?.classList.toggle("d-none", !isLogin);
      document.getElementById("pageRegisterForm")?.classList.toggle("d-none", isLogin);
      if (isLogin) {
        const blk = document.getElementById("loginCaptchaBlock");
        if (blk && !blk.classList.contains("d-none")) {
          refreshCaptcha("login", true);
        }
      } else {
        refreshCaptcha("reg", true);
      }
    });
  });

  document.getElementById("pageLoginForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const redirect = e.currentTarget.dataset.redirect || "/";
    const blk = document.getElementById("loginCaptchaBlock");
    try {
      const data = await apiFetch("/api/v1/auth/login", "POST", {
        account: document.getElementById("loginAccount").value.trim(),
        password: document.getElementById("loginPassword").value,
        captcha_id: document.getElementById("loginCaptchaId").value,
        captcha_answer: document.getElementById("loginCaptchaInput").value.trim(),
      });
      flashTip(`登录成功，欢迎回来 ${data.user?.username || ""}`, "success");
      window.location.href = redirect;
    } catch (err) {
      if (err?.payload?.captcha_required || (blk && !blk.classList.contains("d-none"))) {
        blk?.classList.remove("d-none");
        await refreshCaptcha("login", true);
        document.getElementById("loginCaptchaInput")?.focus();
      }
    }
  });

  document.getElementById("pageRegisterForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const redirect = form.dataset.redirect || "/";
    const regCoins = Number(form.dataset.regCoins ?? 80);
    try {
      const data = await apiFetch("/api/v1/auth/register", "POST", {
        username: document.getElementById("regName").value.trim(),
        email: document.getElementById("regEmail").value.trim(),
        password: document.getElementById("regPwd").value,
        invite_code: document.getElementById("regInviteCode")?.value.trim() || "",
        captcha_id: document.getElementById("regCaptchaId").value,
        captcha_answer: document.getElementById("regCaptchaInput").value.trim(),
      });
      const coinNote = regCoins > 0 ? `！已赠送 ${regCoins} 铜币` : "！";
      flashTip(`注册成功，欢迎加入社区 ${data.user?.username || ""}${coinNote}`, "success");
      window.location.href = redirect;
    } catch {
      refreshCaptcha("reg", true);
    }
  });

  // Reusable Bootstrap Confirm Modal
  function showConfirmModal({ title = "确认操作", message = "确定要执行此操作吗？", confirmText = "确认执行", danger = true } = {}) {
    return new Promise((resolve) => {
      const el = document.getElementById("forumConfirmModal");
      if (!el) {
        resolve(false);
        return;
      }
      document.getElementById("forumConfirmTitleText").textContent = title;
      document.getElementById("forumConfirmBody").textContent = message;
      const okBtn = document.getElementById("forumConfirmOkBtn");
      const iconEl = document.getElementById("forumConfirmIcon");
      okBtn.textContent = confirmText;
      okBtn.className = `btn btn-sm ${danger ? "btn-danger" : "forum-btn-primary"}`;
      iconEl.className = danger ? "bi bi-exclamation-triangle-fill text-danger" : "bi bi-question-circle-fill text-primary";

      let settled = false;
      const modal = bootstrap.Modal.getOrCreateInstance(el);

      const handleOk = () => {
        settled = true;
        cleanup();
        modal.hide();
        resolve(true);
      };
      const handleHidden = () => {
        cleanup();
        if (document.querySelectorAll(".modal.show").length > 0) {
          document.body.classList.add("modal-open");
        }
        if (!settled) resolve(false);
      };
      const cleanup = () => {
        okBtn.removeEventListener("click", handleOk);
        el.removeEventListener("hidden.bs.modal", handleHidden);
      };

      okBtn.addEventListener("click", handleOk);
      el.addEventListener("hidden.bs.modal", handleHidden);
      el.style.zIndex = "1085";
      modal.show();
      requestAnimationFrame(() => {
        const backdrops = document.querySelectorAll(".modal-backdrop");
        if (backdrops.length > 1) {
          backdrops[backdrops.length - 1].style.zIndex = "1080";
        }
      });
    });
  }

  window.ForumConfirm = showConfirmModal;

  window.ForumCore = { apiFetch, showToast, flashTip, showConfirmModal, csrfToken, escHTML };

  function applyMarkdownFormat(ta, action) {
    const start = ta.selectionStart ?? ta.value.length;
    const end = ta.selectionEnd ?? ta.value.length;
    const selected = ta.value.slice(start, end);
    const wrap = (before, after, placeholder) => {
      const inner = selected || placeholder;
      const next = before + inner + after;
      ta.setRangeText(next, start, end, "select");
      if (!selected) {
        ta.setSelectionRange(start + before.length, start + before.length + inner.length);
      }
    };
    const prefixLines = (prefix, placeholder) => {
      const text = selected || placeholder;
      const needLeadNL = start > 0 && ta.value[start - 1] !== "\n" ? "\n" : "";
      const formatted = text.split("\n").map((line, i) => {
        const p = typeof prefix === "function" ? prefix(i) : prefix;
        return p + line;
      }).join("\n");
      const next = needLeadNL + formatted;
      ta.setRangeText(next, start, end, "end");
      if (!selected) {
        const pLen = (typeof prefix === "function" ? prefix(0) : prefix).length;
        ta.setSelectionRange(start + needLeadNL.length + pLen, start + next.length);
      }
    };

    switch (action) {
      case "heading":
        prefixLines("## ", "小节标题");
        break;
      case "bold":
        wrap("**", "**", "加粗文字");
        break;
      case "italic":
        wrap("*", "*", "斜体文字");
        break;
      case "strike":
        wrap("~~", "~~", "删除线文字");
        break;
      case "quote":
        prefixLines("> ", "引用内容");
        break;
      case "ul":
        prefixLines("- ", "列表项");
        break;
      case "ol":
        prefixLines((i) => `${i + 1}. `, "列表项");
        break;
      case "code":
        wrap("`", "`", "code");
        break;
      case "codeblock": {
        const inner = selected || "// 在此输入代码";
        const lead = start > 0 && ta.value[start - 1] !== "\n" ? "\n" : "";
        const next = `${lead}\`\`\`\n${inner}\n\`\`\`\n`;
        ta.setRangeText(next, start, end, "end");
        if (!selected) {
          const offset = start + lead.length + 4;
          ta.setSelectionRange(offset, offset + inner.length);
        }
        break;
      }
      case "link":
        if (selected && /^https?:\/\//i.test(selected.trim())) {
          wrap("[链接描述](", ")", "");
        } else {
          wrap("[", "](https://)", "链接文字");
        }
        break;
      case "hr": {
        const lead = start > 0 && ta.value[start - 1] !== "\n" ? "\n\n" : "\n";
        ta.setRangeText(`${lead}---\n\n`, start, end, "end");
        break;
      }
      case "hide-reply":
      case "hide-coin-10":
      case "hide-coin-30": {
        const marker = action === "hide-reply" ? ":::reply" : action === "hide-coin-30" ? ":::coin=30" : ":::coin=10";
        const placeholder = action === "hide-reply" ? "在此输入参与回复后可见的隐藏内容..." : "在此输入支付铜币解锁后可见的隐藏内容（如提取码、详细配置）...";
        const inner = selected || placeholder;
        const lead = start > 0 && ta.value[start - 1] !== "\n" ? "\n" : "";
        const next = `${lead}${marker}\n${inner}\n:::\n`;
        ta.setRangeText(next, start, end, "end");
        if (!selected) {
          const offset = start + lead.length + marker.length + 1;
          ta.setSelectionRange(offset, offset + inner.length);
        }
        break;
      }
    }
    ta.focus();
    ta.dispatchEvent(new Event("input", { bubbles: true }));
  }

  // @username 智能补全浮层（优先推荐同帖作者与参与坛友）
  (() => {
    const popover = document.createElement("div");
    popover.className = "forum-mention-popover d-none";
    document.body.appendChild(popover);

    let activeTa = null;
    let mentionStart = -1;
    let candidates = [];
    let activeIdx = 0;
    let timer = null;
    let reqSeq = 0;

    function closePopover() {
      popover.classList.add("d-none");
      popover.innerHTML = "";
      activeTa = null;
      mentionStart = -1;
      candidates = [];
      activeIdx = 0;
    }

    function positionPopover(ta) {
      const rect = ta.getBoundingClientRect();
      const top = window.scrollY + rect.top + Math.min(rect.height, 44);
      const left = Math.min(window.scrollX + rect.left + 12, window.scrollX + window.innerWidth - 252);
      popover.style.top = `${top}px`;
      popover.style.left = `${Math.max(8, left)}px`;
    }

    function applySelection(idx) {
      const item = candidates[idx];
      if (!item || !activeTa || mentionStart < 0) return;
      const caret = activeTa.selectionStart ?? activeTa.value.length;
      const replacement = `@${item.username} `;
      activeTa.setRangeText(replacement, mentionStart, caret, "end");
      activeTa.focus();
      activeTa.dispatchEvent(new Event("input", { bubbles: true }));
      closePopover();
    }

    function renderList() {
      if (!candidates.length || !activeTa) {
        closePopover();
        return;
      }
      popover.innerHTML = `
        <div class="forum-mention-head">提及坛友 <span class="text-muted">↑↓ 选择 · Enter 确认</span></div>
        ${candidates.map((u, i) => `
          <button type="button" class="forum-mention-item ${i === activeIdx ? "active" : ""}" data-idx="${i}">
            <img src="${escHTML(u.avatar)}" alt="" class="forum-mention-avatar">
            <span class="forum-mention-name">${escHTML(u.username)}</span>
            ${u.tag ? `<span class="forum-mention-tag">${escHTML(u.tag)}</span>` : `<span class="forum-mention-role">${escHTML(u.role_title || "")}</span>`}
          </button>
        `).join("")}
      `;
      positionPopover(activeTa);
      popover.classList.remove("d-none");
    }

    function detectMentionContext(ta) {
      const pos = ta.selectionStart;
      if (typeof pos !== "number" || pos !== ta.selectionEnd) return null;
      const before = ta.value.slice(0, pos);
      const match = before.match(/(?:^|[\s([{"'，。！？；：])@([\p{L}\p{N}_-]{0,16})$/u);
      if (!match) return null;
      const query = match[1] || "";
      const atPos = pos - query.length - 1;
      return { atPos, query };
    }

    function scheduleLookup(ta) {
      const ctx = detectMentionContext(ta);
      if (!ctx) {
        closePopover();
        return;
      }
      activeTa = ta;
      mentionStart = ctx.atPos;
      clearTimeout(timer);
      const seq = ++reqSeq;
      timer = setTimeout(async () => {
        const threadId = ta.dataset.threadId || document.getElementById("replyForm")?.dataset.threadId || "";
        const qs = new URLSearchParams({ q: ctx.query });
        if (threadId) qs.set("thread_id", threadId);
        try {
          const resp = await fetch(`/api/v1/users/suggest?${qs.toString()}`);
          const json = await resp.json();
          if (seq !== reqSeq || activeTa !== ta) return;
          if (!resp.ok || json.code !== 0 || !Array.isArray(json.data?.users)) {
            closePopover();
            return;
          }
          candidates = json.data.users;
          activeIdx = 0;
          renderList();
        } catch {
          closePopover();
        }
      }, 110);
    }

    document.addEventListener("input", (e) => {
      const ta = e.target?.closest?.(".js-md-editor");
      if (ta) scheduleLookup(ta);
    });

    document.addEventListener("keydown", (e) => {
      if (popover.classList.contains("d-none") || !activeTa || e.target !== activeTa) return;
      if (e.key === "ArrowDown") {
        e.preventDefault();
        activeIdx = (activeIdx + 1) % candidates.length;
        renderList();
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        activeIdx = (activeIdx - 1 + candidates.length) % candidates.length;
        renderList();
      } else if (e.key === "Enter" || e.key === "Tab") {
        e.preventDefault();
        applySelection(activeIdx);
      } else if (e.key === "Escape") {
        e.preventDefault();
        closePopover();
      }
    });

    popover.addEventListener("mousedown", (e) => {
      const btn = e.target.closest(".forum-mention-item");
      if (!btn) return;
      e.preventDefault();
      applySelection(Number(btn.dataset.idx));
    });

    document.addEventListener("click", (e) => {
      const trigger = e.target.closest(".js-mention-btn");
      if (trigger) {
        const ta = document.getElementById(trigger.dataset.target);
        if (!ta) return;
        const start = ta.selectionStart ?? ta.value.length;
        const end = ta.selectionEnd ?? ta.value.length;
        const needSpace = start > 0 && !/[\s([{"'，。！？；：]/.test(ta.value[start - 1]) ? " " : "";
        ta.setRangeText(`${needSpace}@`, start, end, "end");
        ta.focus();
        scheduleLookup(ta);
        return;
      }
      if (!e.target.closest(".forum-mention-popover") && e.target !== activeTa) {
        closePopover();
      }
    });
  })();


  // 编辑器快捷键（发帖与回复通用）：Ctrl/Cmd + B 加粗，Ctrl/Cmd + I 斜体
  document.addEventListener("keydown", (e) => {
    if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
    const ta = e.target?.closest?.(".js-md-editor");
    if (!ta) return;
    const key = e.key.toLowerCase();
    if (key === "b") {
      e.preventDefault();
      applyMarkdownFormat(ta, "bold");
    } else if (key === "i") {
      e.preventDefault();
      applyMarkdownFormat(ta, "italic");
    }
  });

  // Markdown live preview toggle (new_post & reply box)
  document.addEventListener("click", async (e) => {
    const fmtBtn = e.target.closest(".js-md-format");
    if (fmtBtn) {
      const ta = document.getElementById(fmtBtn.dataset.target);
      if (!ta) return;
      applyMarkdownFormat(ta, fmtBtn.dataset.md);
      return;
    }

    const tplBtn = e.target.closest(".js-post-template");
    if (tplBtn) {
      const ta = document.getElementById("editorContent");
      const label = tplBtn.dataset.label || "模板";
      const content = tplBtn.dataset.content || "";
      const titleHint = tplBtn.dataset.titleHint || "";
      if (!ta || !content) return;
      const fill = () => {
        ta.value = content;
        ta.dispatchEvent(new Event("input", { bubbles: true }));
        ta.focus();
        const titleEl = document.getElementById("editorTitle");
        if (titleEl && !titleEl.value.trim() && titleHint) {
          titleEl.placeholder = titleHint;
        }
        showToast(`已套用「${label}」模板`, "success");
      };
      if (ta.value.trim()) {
        const ok = await showConfirmModal({
          title: "套用发帖模板",
          message: `当前正文已有内容，确定使用「${label}」模板替换吗？`,
          confirmText: "确认替换",
          danger: false,
        });
        if (!ok) return;
      }
      fill();
      return;
    }

    const toggleBtn = e.target.closest(".js-md-preview-toggle");
    if (toggleBtn) {
      const srcEl = document.getElementById(toggleBtn.dataset.source);
      const previewEl = document.getElementById(toggleBtn.dataset.preview);
      if (!srcEl || !previewEl) return;
      const iconOnly = toggleBtn.dataset.iconOnly === "1";
      const showingPreview = !previewEl.classList.contains("d-none");
      if (showingPreview) {
        previewEl.classList.add("d-none");
        srcEl.classList.remove("d-none");
        toggleBtn.classList.remove("active");
        toggleBtn.title = "实时预览";
        toggleBtn.innerHTML = iconOnly ? '<i class="bi bi-eye"></i>' : '<i class="bi bi-eye me-1"></i>预览';
        return;
      }
      const md = srcEl.value.trim();
      if (!md) {
        showToast("请先输入内容再预览", "info");
        return;
      }
      toggleBtn.disabled = true;
      try {
        const data = await apiFetch("/api/v1/markdown/preview", "POST", { content: md });
        previewEl.innerHTML = data.html || '<span class="text-muted small">暂无内容</span>';
        highlightCodeBlocks(previewEl);
        srcEl.classList.add("d-none");
        previewEl.classList.remove("d-none");
        toggleBtn.classList.add("active");
        toggleBtn.title = "返回编辑";
        toggleBtn.innerHTML = iconOnly ? '<i class="bi bi-pencil"></i>' : '<i class="bi bi-pencil me-1"></i>返回编辑';
      } catch {
      } finally {
        toggleBtn.disabled = false;
      }
      return;
    }

    // Follow / unfollow user
    const followUserBtn = e.target.closest(".js-follow-user");
    if (followUserBtn) {
      const uname = followUserBtn.dataset.username;
      try {
        const data = await apiFetch(`/api/v1/users/${encodeURIComponent(uname)}/follow`, "POST");
        followUserBtn.className = `btn btn-sm ${data.followed ? "forum-btn-primary" : "forum-btn-ghost"} ${followUserBtn.classList.contains("flex-grow-1") ? "flex-grow-1" : ""} js-follow-user`;
        followUserBtn.innerHTML = data.followed ? '<i class="bi bi-check2 me-1"></i>已关注' : '<i class="bi bi-plus me-1"></i>关注';
        const cntEl = document.getElementById("profileFollowersCount");
        if (cntEl && typeof data.followers_count === "number") {
          cntEl.textContent = String(data.followers_count);
        }
        showToast(data.followed ? `已关注 ${uname}` : `已取消关注 ${uname}`, "success");
      } catch {}
      return;
    }

    // Open content report modal
    const reportBtn = e.target.closest(".js-open-report");
    if (reportBtn) {
      const modalEl = document.getElementById("forumReportModal");
      if (!modalEl) return;
      document.getElementById("reportTargetType").value = reportBtn.dataset.type || "thread";
      document.getElementById("reportTargetId").value = reportBtn.dataset.id || "";
      document.getElementById("reportTargetLabel").textContent = reportBtn.dataset.label || "";
      document.getElementById("reportDetailInput").value = "";
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }
  });

  // Submit content report
  document.getElementById("forumReportForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await apiFetch("/api/v1/reports", "POST", {
        target_type: document.getElementById("reportTargetType").value,
        target_id: Number(document.getElementById("reportTargetId").value),
        reason: document.getElementById("reportReasonSelect").value,
        detail: document.getElementById("reportDetailInput").value.trim(),
      });
      bootstrap.Modal.getInstance(document.getElementById("forumReportModal"))?.hide();
      showToast("举报已提交，版主核实后会通过系统消息反馈给你", "success");
    } catch {}
  });

  // Change password on profile settings
  document.getElementById("changePasswordForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const oldPassword = document.getElementById("oldPwdInput").value;
    const newPassword = document.getElementById("newPwdInput").value;
    const confirmPassword = document.getElementById("confirmPwdInput").value;
    if (newPassword !== confirmPassword) {
      showToast("两次输入的新密码不一致", "warning");
      return;
    }
    try {
      await apiFetch("/api/v1/profile/password", "PUT", {
        old_password: oldPassword,
        new_password: newPassword,
      });
      e.currentTarget.reset();
      showToast("密码修改成功，下次请使用新密码登录", "success");
    } catch {}
  });


  // Auto-save drafts in localStorage (New Post & Thread Reply)
  (() => {
    const postForm = document.getElementById("postEditorForm");
    if (postForm && !postForm.dataset.editId) {
      const DRAFT_KEY = "kubbs_draft_new_post";
      const titleEl = document.getElementById("editorTitle");
      const contentEl = document.getElementById("editorContent");
      const tagsEl = document.getElementById("editorTags");
      const statusEl = document.getElementById("postDraftStatus");
      const clearBtn = document.getElementById("btnClearPostDraft");

      try {
        const saved = JSON.parse(localStorage.getItem(DRAFT_KEY) || "null");
        if (saved && (saved.title || saved.content)) {
          if (titleEl && !titleEl.value && saved.title) titleEl.value = saved.title;
          if (contentEl && !contentEl.value && saved.content) contentEl.value = saved.content;
          if (tagsEl && !tagsEl.value && saved.tags) tagsEl.value = saved.tags;
          if (statusEl) statusEl.textContent = "已恢复上次未发布草稿";
          clearBtn?.classList.remove("d-none");
        }
      } catch {}

      const savePostDraft = () => {
        const title = titleEl?.value || "";
        const content = contentEl?.value || "";
        const tags = tagsEl?.value || "";
        if (!title.trim() && !content.trim()) {
          localStorage.removeItem(DRAFT_KEY);
          clearBtn?.classList.add("d-none");
          if (statusEl) statusEl.textContent = "";
          return;
        }
        localStorage.setItem(DRAFT_KEY, JSON.stringify({ title, content, tags, ts: Date.now() }));
        if (statusEl) statusEl.textContent = "草稿已自动保存";
        clearBtn?.classList.remove("d-none");
      };

      titleEl?.addEventListener("input", savePostDraft);
      contentEl?.addEventListener("input", savePostDraft);
      tagsEl?.addEventListener("input", savePostDraft);

      clearBtn?.addEventListener("click", () => {
        localStorage.removeItem(DRAFT_KEY);
        if (titleEl) titleEl.value = "";
        if (contentEl) {
          contentEl.value = "";
          contentEl.classList.remove("d-none");
        }
        if (tagsEl) tagsEl.value = "";
        const previewEl = document.getElementById("editorPreviewBox");
        if (previewEl) previewEl.classList.add("d-none");
        const toggleBtn = postForm.querySelector(".js-md-preview-toggle");
        if (toggleBtn) toggleBtn.innerHTML = '<i class="bi bi-eye me-1"></i>实时预览';
        if (statusEl) statusEl.textContent = "";
        clearBtn.classList.add("d-none");
        showToast("已清空本地草稿", "info");
      });
    }

    const replyForm = document.getElementById("replyForm");
    if (replyForm) {
      const tid = replyForm.dataset.threadId;
      const DRAFT_KEY = `kubbs_draft_reply_${tid}`;
      const ta = document.getElementById("replyTextarea");
      const hint = document.getElementById("replyDraftHint");
      const saved = localStorage.getItem(DRAFT_KEY);
      if (ta && saved && !ta.value) {
        ta.value = saved;
        if (hint) hint.textContent = "已恢复上次回复草稿";
      }
      ta?.addEventListener("input", () => {
        if (ta.value.trim()) {
          localStorage.setItem(DRAFT_KEY, ta.value);
          if (hint) hint.textContent = "回复草稿已自动保存";
        } else {
          localStorage.removeItem(DRAFT_KEY);
          if (hint) hint.textContent = "支持自动暂存草稿";
        }
      });
    }
  })();

  // Monokai 语法高亮 + 一键复制按钮
  function highlightCodeBlocks(root = document) {
    if (typeof window.hljs !== "undefined") {
      root.querySelectorAll(".forum-post-content pre code").forEach((codeEl) => {
        if (codeEl.dataset.highlighted) return;
        window.hljs.highlightElement(codeEl);
      });
    }
    root.querySelectorAll(".forum-post-content pre").forEach((pre) => {
      if (pre.querySelector(".forum-code-copy-btn")) return;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "forum-code-copy-btn";
      btn.innerHTML = '<i class="bi bi-clipboard me-1"></i>复制';
      btn.addEventListener("click", async () => {
        const code = pre.querySelector("code")?.textContent || pre.textContent || "";
        try {
          await navigator.clipboard.writeText(code);
          btn.innerHTML = '<i class="bi bi-check2 text-success me-1"></i>已复制';
          setTimeout(() => {
            btn.innerHTML = '<i class="bi bi-clipboard me-1"></i>复制';
          }, 1500);
        } catch {
          showToast("复制失败，请手动选中复制", "warning");
        }
      });
      pre.appendChild(btn);
    });
  }
  highlightCodeBlocks(document);

  // Image lightbox, own thread/reply edit/delete, best answer, recycle bin & friend links
  document.addEventListener("click", async (e) => {
    const img = e.target.closest(".forum-post-content img");
    if (img) {
      const modalEl = document.getElementById("forumLightboxModal");
      if (modalEl) {
        const src = img.getAttribute("src") || "";
        document.getElementById("lightboxImg").src = src;
        document.getElementById("lightboxOrigLink").href = src;
        bootstrap.Modal.getOrCreateInstance(modalEl).show();
      }
      return;
    }

    const delThreadBtn = e.target.closest(".js-delete-own-thread");
    if (delThreadBtn) {
      const title = delThreadBtn.dataset.title || `#${delThreadBtn.dataset.id}`;
      const ok = await showConfirmModal({
        title: "确认删除主题",
        message: `确定要删除你的主题《${title}》吗？删除后前台将不再可见。`,
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      try {
        const data = await apiFetch(`/api/v1/threads/${delThreadBtn.dataset.id}`, "DELETE");
        flashTip("主题已删除", "success");
        window.location.href = data?.board_slug ? `/b/${data.board_slug}` : "/";
      } catch {}
      return;
    }

    const editReplyBtn = e.target.closest(".js-edit-own-reply");
    if (editReplyBtn) {
      const modalEl = document.getElementById("editReplyModal");
      if (!modalEl) return;
      document.getElementById("editReplyId").value = editReplyBtn.dataset.replyId;
      document.getElementById("editReplyContent").value = editReplyBtn.dataset.content || "";
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const delReplyBtn = e.target.closest(".js-delete-own-reply");
    if (delReplyBtn) {
      const ok = await showConfirmModal({
        title: "确认删除回复",
        message: `确定要删除你的 #${delReplyBtn.dataset.floor} 楼回复吗？`,
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/replies/${delReplyBtn.dataset.replyId}`, "DELETE");
        flashTip("回复已删除", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const acceptBtn = e.target.closest(".js-accept-answer");
    if (acceptBtn) {
      const replyID = Number(acceptBtn.dataset.replyId || 0);
      const ok = await showConfirmModal({
        title: replyID > 0 ? "采纳为最佳答案" : "取消最佳答案",
        message:
          replyID > 0
            ? "确定要将该楼层采纳为最佳答案吗？该回答将置顶高亮展示，并向答主发放系统奖励。"
            : "确定要取消当前的最佳答案标记吗？",
        confirmText: replyID > 0 ? "确认采纳" : "确认取消",
        danger: false,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/threads/${acceptBtn.dataset.threadId}/accept`, "POST", { reply_id: replyID });
        flashTip(replyID > 0 ? "已采纳为最佳答案！" : "已取消最佳答案标记", "success");
        window.location.reload();
      } catch {}
      return;
    }

  });

  document.getElementById("editReplyForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const id = document.getElementById("editReplyId").value;
    const content = document.getElementById("editReplyContent").value.trim();
    if (!content) return;
    try {
      await apiFetch(`/api/v1/replies/${id}`, "PUT", { content });
      bootstrap.Modal.getInstance(document.getElementById("editReplyModal"))?.hide();
      flashTip("回复修改已保存", "success");
      window.location.reload();
    } catch {}
  });


  // Custom avatar upload (coin-gated, immediate apply)
  const avatarBtn = document.getElementById("btnUploadCustomAvatar");
  const avatarInput = document.getElementById("customAvatarFileInput");
  avatarBtn?.addEventListener("click", () => {
    if (!avatarInput) return;
    avatarInput.value = "";
    avatarInput.click();
  });
  avatarInput?.addEventListener("change", async () => {
    const file = avatarInput.files?.[0];
    if (!file) return;
    const maxAvatarMB = Number(document.body.dataset.maxAvatarMb || 2);
    if (file.size > maxAvatarMB * 1024 * 1024) {
      showToast(`头像图片不能超过 ${maxAvatarMB}MB`, "warning");
      return;
    }
    const cost = Number(avatarBtn?.dataset.cost || 0);
    if (cost > 0) {
      const ok = await showConfirmModal({
        title: "确认上传自定义头像",
        message: `上传自定义头像将消耗 ${cost} 铜币并立即生效，确定继续吗？`,
        confirmText: `消耗 ${cost} 铜币上传`,
        danger: false,
      });
      if (!ok) return;
    }
    const formData = new FormData();
    formData.append("file", file);
    showToast("正在上传自定义头像...", "info");
    try {
      const resp = await fetch("/api/v1/profile/avatar/upload", {
        method: "POST",
        headers: { "X-CSRF-Token": csrfToken },
        body: formData,
      });
      const json = await resp.json().catch(() => ({ code: resp.status, message: "上传失败" }));
      if (!resp.ok || json.code !== 0) {
        showToast(json.message || "头像上传失败", "error");
        return;
      }
      flashTip(
        json.data?.coins_spent > 0
          ? `自定义头像更换成功！已消耗 ${json.data.coins_spent} 铜币`
          : "自定义头像更换成功！",
        "success"
      );
      window.location.reload();
    } catch {
      showToast("头像上传失败，请稍后重试", "error");
    }
  });

  // Profile cover picker & custom cover upload (coin-gated, immediate apply)
  (() => {
    const previewEl = document.getElementById("coverModalPreview");
    const posSlider = document.getElementById("coverPosYSlider");
    const posVal = document.getElementById("coverPosYVal");
    const selectedInput = document.getElementById("selectedCoverInput");
    const saveBtn = document.getElementById("btnSaveProfileCover");
    const uploadBtn = document.getElementById("btnUploadCustomCover");
    const uploadInput = document.getElementById("customCoverFileInput");
    if (!previewEl) return;

    document.querySelectorAll("#coverPickerGrid .forum-cover-pick").forEach((btn) => {
      btn.addEventListener("click", () => {
        document.querySelectorAll("#coverPickerGrid .forum-cover-pick").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        const path = btn.dataset.cover || "";
        if (selectedInput) selectedInput.value = path;
        previewEl.style.backgroundImage = `url('${path}')`;
      });
    });

    posSlider?.addEventListener("input", () => {
      const y = Number(posSlider.value || 50);
      if (posVal) posVal.textContent = `${y}%`;
      previewEl.style.backgroundPosition = `center ${y}%`;
    });

    saveBtn?.addEventListener("click", async () => {
      const cover = selectedInput?.value || "";
      const posY = Number(posSlider?.value || 50);
      try {
        await apiFetch("/api/v1/profile/cover", "PUT", {
          cover,
          cover_pos_y: posY,
        });
        flashTip("个人主页封面已更新", "success");
        window.location.reload();
      } catch {}
    });

    uploadBtn?.addEventListener("click", () => {
      if (!uploadInput) return;
      uploadInput.value = "";
      uploadInput.click();
    });

    uploadInput?.addEventListener("change", async () => {
      const file = uploadInput.files?.[0];
      if (!file) return;
      const maxCoverMB = Number(document.body.dataset.maxCoverMb || 5);
      if (file.size > maxCoverMB * 1024 * 1024) {
        showToast(`封面图片不能超过 ${maxCoverMB}MB`, "warning");
        return;
      }
      const cost = Number(uploadBtn?.dataset.cost || 0);
      if (cost > 0) {
        const ok = await showConfirmModal({
          title: "确认上传自定义封面",
          message: `上传自定义主页封面将消耗 ${cost} 铜币并立即生效，确定继续吗？`,
          confirmText: `消耗 ${cost} 铜币上传`,
          danger: false,
        });
        if (!ok) return;
      }
      const formData = new FormData();
      formData.append("file", file);
      formData.append("cover_pos_y", String(Number(posSlider?.value || 50)));
      showToast("正在上传自定义封面...", "info");
      try {
        const resp = await fetch("/api/v1/profile/cover/upload", {
          method: "POST",
          headers: { "X-CSRF-Token": csrfToken },
          body: formData,
        });
        const json = await resp.json().catch(() => ({ code: resp.status, message: "上传失败" }));
        if (!resp.ok || json.code !== 0) {
          showToast(json.message || "封面上传失败", "error");
          return;
        }
        flashTip(
          json.data?.coins_spent > 0
            ? `自定义封面更换成功！已消耗 ${json.data.coins_spent} 铜币`
            : "自定义封面更换成功！",
          "success"
        );
        window.location.reload();
      } catch {
        showToast("封面上传失败，请稍后重试", "error");
      }
    });
  })();

  // Check-in calendar modal + retro check-in card
  (() => {
    const modalEl = document.getElementById("checkinCalendarModal");
    if (!modalEl) return;

    async function loadCalendar() {
      const grid = document.getElementById("calDaysGrid");
      try {
        const cal = await apiFetch("/api/v1/checkin/calendar", "GET");
        document.getElementById("calModalTitle").textContent = `${cal.year} 年 ${cal.month} 月签到日历`;
        document.getElementById("calCheckedCount").textContent = String(cal.checked_days || 0);
        document.getElementById("calStreakCount").textContent = String(cal.streak || 0);
        const hintEl = document.getElementById("calRetroHint");
        if (hintEl) {
          const remain = Math.max(0, (cal.retro_monthly_limit || 3) - (cal.retro_used_count || 0));
          hintEl.textContent = cal.retro_card_active
            ? `近 ${cal.retro_max_days_ago || 3} 天可补 · 剩余 ${remain}/${cal.retro_monthly_limit || 3} 次 · ${cal.retro_card_price} 币/天`
            : "补签卡暂未开放";
        }
        grid.innerHTML = "";
        for (let i = 0; i < (cal.first_weekday || 0); i++) {
          const blank = document.createElement("div");
          grid.appendChild(blank);
        }
        (cal.days || []).forEach((d) => {
          const el = document.createElement(d.can_retro ? "button" : "div");
          if (d.can_retro) el.type = "button";
          el.className = `forum-cal-day${d.checked_in ? " checked" : ""}${d.is_today ? " today" : ""}${d.can_retro ? " can-retro" : ""}`;
          el.innerHTML = `<span>${d.day}</span>${d.checked_in ? '<i class="bi bi-check" style="font-size:10px;"></i>' : (d.can_retro ? '<span style="font-size:9px;color:#d97706;">补签</span>' : "")}`;
          if (d.can_retro) {
            el.addEventListener("click", async () => {
              const price = cal.retro_card_price || 0;
              const ok = await showConfirmModal({
                title: "使用补签卡",
                message: price > 0
                  ? `确定消耗 ${price} 铜币补签 ${d.date} 吗？（同时获得 +1 威望并恢复连签统计）`
                  : `确定补签 ${d.date} 吗？`,
                confirmText: price > 0 ? `消耗 ${price} 铜币补签` : "确认补签",
                danger: false,
              });
              if (!ok) return;
              try {
                const res = await apiFetch("/api/v1/checkin/retro", "POST", { date: d.date });
                showToast(`补签成功！当前已连签 ${res.streak} 天`, "success");
                await loadCalendar();
              } catch {}
            });
          }
          grid.appendChild(el);
        });
      } catch {
        grid.innerHTML = '<div class="text-center text-muted small py-4" style="grid-column: 1 / -1;">加载签到日历失败</div>';
      }
    }

    document.addEventListener("click", (e) => {
      if (!e.target.closest(".js-open-checkin-cal")) return;
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      loadCalendar();
    });
  })();

  // Claim daily community task, equip achievement, pin profile thread
  document.addEventListener("click", async (e) => {
    const claimBtn = e.target.closest(".js-claim-task");
    if (claimBtn) {
      const code = claimBtn.dataset.code || "";
      try {
        const res = await apiFetch("/api/v1/tasks/claim", "POST", { code });
        flashTip(`任务奖励已领取：+${res.reward_coins} 铜币、+${res.reward_rep} 威望`, "success");
        window.location.reload();
      } catch {}
      return;
    }

    const achCard = e.target.closest(".js-equip-achievement");
    if (achCard) {
      const code = achCard.dataset.code || "";
      try {
        await apiFetch("/api/v1/profile/achievement/equip", "POST", { code });
        flashTip(code ? "已佩戴该社区成就" : "已取消佩戴成就", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const pinBtn = e.target.closest(".js-pin-profile-thread");
    if (pinBtn) {
      const tid = Number(pinBtn.dataset.threadId || 0);
      try {
        await apiFetch("/api/v1/profile/pin-thread", "PUT", { thread_id: tid > 0 ? tid : null });
        flashTip(tid > 0 ? "已置顶为主页代表作" : "已取消代表作置顶", "success");
        window.location.reload();
      } catch {}
    }
  });

  // Flat curated community emoji picker (no categories, Light/Dark adaptive)
  (() => {
    const EMOJIS = [
      ["😄", "开心"], ["😂", "笑哭"], ["🤣", "大笑"], ["😊", "微笑"],
      ["😎", "墨镜/酷"], ["🤔", "思考"], ["😅", "汗颜"], ["😭", "大哭"],
      ["😡", "生气"], ["😱", "震惊"], ["🥳", "庆祝"], ["🤝", "握手"],
      ["👍", "点赞"], ["👎", "反对"], ["👏", "鼓掌"], ["🙏", "感谢"],
      ["🔥", "火热"], ["💯", "满分"], ["🎉", "撒花"], ["❤️", "喜欢"],
      ["💻", "笔记本"], ["⌨️", "键盘"], ["🖥️", "台式机"], ["🔧", "硬件折腾"],
      ["🛠️", "魔改工具"], ["⚡", "极速"], ["🚀", "起飞"], ["🐛", "Bug"],
      ["☕", "咖啡"], ["🍵", "茶馆"], ["📷", "摄影"], ["💾", "存储/NAS"],
    ];

    let activePopover = null;
    let activeTargetId = null;

    function closePopover() {
      if (activePopover) {
        activePopover.remove();
        activePopover = null;
        activeTargetId = null;
      }
    }

    document.addEventListener("click", (e) => {
      const toggleBtn = e.target.closest(".js-emoji-toggle");
      if (toggleBtn) {
        e.stopPropagation();
        const targetId = toggleBtn.dataset.target;
        if (activePopover && activeTargetId === targetId) {
          closePopover();
          return;
        }
        closePopover();

        const pop = document.createElement("div");
        pop.className = "forum-emoji-popover";
        pop.setAttribute("role", "dialog");
        pop.setAttribute("aria-label", "选择表情");
        const grid = document.createElement("div");
        grid.className = "forum-emoji-grid";
        EMOJIS.forEach(([ch, label]) => {
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = "forum-emoji-item";
          btn.textContent = ch;
          btn.title = label;
          btn.dataset.emoji = ch;
          grid.appendChild(btn);
        });
        pop.appendChild(grid);

        toggleBtn.parentElement.appendChild(pop);
        activePopover = pop;
        activeTargetId = targetId;
        return;
      }

      const emojiBtn = e.target.closest(".forum-emoji-item");
      if (emojiBtn && activeTargetId) {
        e.stopPropagation();
        const ta = document.getElementById(activeTargetId);
        if (ta) {
          // If preview mode is currently active, switch back to textarea
          if (ta.classList.contains("d-none")) {
            const previewToggle = ta.closest("form")?.querySelector(".js-md-preview-toggle");
            previewToggle?.click();
          }
          const emoji = emojiBtn.dataset.emoji || "";
          const start = ta.selectionStart ?? ta.value.length;
          const end = ta.selectionEnd ?? ta.value.length;
          ta.setRangeText(emoji, start, end, "end");
          ta.focus();
          ta.dispatchEvent(new Event("input", { bubbles: true }));
        }
        return;
      }

      if (activePopover && !e.target.closest(".forum-emoji-popover")) {
        closePopover();
      }
    });

    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && activePopover) closePopover();
    });
  })();
})();
