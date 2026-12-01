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
      throw new Error(json.message || "request failed");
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

  // Avatar picker & Profile settings
  document.querySelectorAll(".forum-avatar-pick").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll(".forum-avatar-pick").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      const hidden = document.getElementById("setAvatar");
      if (hidden) hidden.value = btn.dataset.avatar;
      const previewImg = document.getElementById("settingsPreviewAvatar");
      if (previewImg && btn.dataset.avatar) previewImg.src = btn.dataset.avatar;
    });
  });

  // 账号设置页：实时字数统计、签名名片同步、分区导航高亮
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
  bindCharCounter("setBio", "bioCharCount");
  bindCharCounter("setSig", "sigCharCount", (val) => {
    const previewSig = document.getElementById("settingsPreviewSig");
    if (previewSig) {
      previewSig.textContent = val.trim() || "还没有设置个性签名，写一句话介绍自己吧";
    }
  });
  document.querySelectorAll(".forum-settings-nav-link").forEach((link) => {
    link.addEventListener("click", () => {
      document.querySelectorAll(".forum-settings-nav-link").forEach((a) => a.classList.remove("active"));
      link.classList.add("active");
    });
  });

  document.getElementById("profileSettingsForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await apiFetch("/api/v1/profile", "PUT", {
        avatar: document.getElementById("setAvatar")?.value || "",
        bio: document.getElementById("setBio").value,
        signature: document.getElementById("setSig").value,
      });
      flashTip("个人资料与头像已更新", "success");
      window.location.reload();
    } catch {}
  });

  // Image upload for post editor & reply box
  const sharedFileInput = document.createElement("input");
  sharedFileInput.type = "file";
  sharedFileInput.accept = "image/jpeg,image/png,image/gif,image/webp";
  sharedFileInput.className = "d-none";
  document.body.appendChild(sharedFileInput);

  let activeUploadTargetId = null;
  document.addEventListener("click", (e) => {
    const btn = e.target.closest(".js-upload-image-btn");
    if (!btn) return;
    activeUploadTargetId = btn.dataset.target;
    sharedFileInput.value = "";
    sharedFileInput.click();
  });

  sharedFileInput.addEventListener("change", async () => {
    const file = sharedFileInput.files?.[0];
    if (!file || !activeUploadTargetId) return;
    if (file.size > 5 * 1024 * 1024) {
      showToast("单张图片不能超过 5MB", "warning");
      return;
    }

    const formData = new FormData();
    formData.append("file", file);

    showToast("正在上传图片...", "info");
    try {
      const resp = await fetch("/api/v1/upload/image", {
        method: "POST",
        headers: { "X-CSRF-Token": csrfToken },
        body: formData,
      });
      const json = await resp.json().catch(() => ({ code: resp.status, message: "上传失败" }));
      if (!resp.ok || json.code !== 0) {
        showToast(json.message || "图片上传失败", "error");
        return;
      }
      const textarea = document.getElementById(activeUploadTargetId);
      if (textarea) {
        const mdImg = `\n![图片](${json.data.url})\n`;
        const start = textarea.selectionStart ?? textarea.value.length;
        const end = textarea.selectionEnd ?? textarea.value.length;
        textarea.setRangeText(mdImg, start, end, "end");
        textarea.focus();
      }
      showToast("图片上传成功，已插入正文", "success");
    } catch {
      showToast("图片上传失败，请稍后重试", "error");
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

  // Auth page forms & arithmetic SVG captcha
  async function refreshCaptcha(prefix) {
    const img = document.getElementById(`${prefix}CaptchaImg`);
    const idInput = document.getElementById(`${prefix}CaptchaId`);
    const ansInput = document.getElementById(`${prefix}CaptchaInput`);
    if (!img || !idInput) return;
    try {
      const resp = await fetch("/api/v1/captcha");
      const json = await resp.json();
      if (resp.ok && json.code === 0 && json.data) {
        idInput.value = json.data.id;
        img.src = json.data.svg_data_uri;
        if (ansInput) ansInput.value = "";
      }
    } catch {}
  }

  if (document.getElementById("loginCaptchaImg")) {
    refreshCaptcha("login");
  }

  document.querySelectorAll(".js-refresh-captcha").forEach((img) => {
    img.addEventListener("click", () => refreshCaptcha(img.dataset.prefix));
  });

  document.querySelectorAll("#authTabs .nav-link").forEach((btn) => {
    btn.addEventListener("click", () => {
      const isLogin = btn.dataset.mode === "login";
      document.querySelectorAll("#authTabs .nav-link").forEach((b) => b.classList.toggle("active", b === btn));
      document.getElementById("pageLoginForm")?.classList.toggle("d-none", !isLogin);
      document.getElementById("pageRegisterForm")?.classList.toggle("d-none", isLogin);
      refreshCaptcha(isLogin ? "login" : "reg");
    });
  });

  document.getElementById("pageLoginForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const redirect = e.currentTarget.dataset.redirect || "/";
    try {
      const data = await apiFetch("/api/v1/auth/login", "POST", {
        account: document.getElementById("loginAccount").value.trim(),
        password: document.getElementById("loginPassword").value,
        captcha_id: document.getElementById("loginCaptchaId").value,
        captcha_answer: document.getElementById("loginCaptchaInput").value.trim(),
      });
      flashTip(`登录成功，欢迎回来 ${data.user?.username || ""}`, "success");
      window.location.href = redirect;
    } catch {
      refreshCaptcha("login");
    }
  });

  document.getElementById("pageRegisterForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const redirect = e.currentTarget.dataset.redirect || "/";
    try {
      const data = await apiFetch("/api/v1/auth/register", "POST", {
        username: document.getElementById("regName").value.trim(),
        email: document.getElementById("regEmail").value.trim(),
        password: document.getElementById("regPwd").value,
        invite_code: document.getElementById("regInviteCode")?.value.trim() || "",
        captcha_id: document.getElementById("regCaptchaId").value,
        captcha_answer: document.getElementById("regCaptchaInput").value.trim(),
      });
      flashTip(`注册成功，欢迎加入社区 ${data.user?.username || ""}！已赠送 80 铜币`, "success");
      window.location.href = redirect;
    } catch {
      refreshCaptcha("reg");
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

  // ---------- Admin Console Actions ----------
  document.addEventListener("click", async (e) => {
    const statusBtn = e.target.closest(".js-user-status");
    if (statusBtn) {
      const status = Number(statusBtn.dataset.status);
      const uname = statusBtn.dataset.username || `#${statusBtn.dataset.userId}`;
      const statusText = status === 3 ? "封禁" : status === 2 ? "禁言" : "恢复正常";
      const ok = await showConfirmModal({
        title: `确认${statusText}用户`,
        message: `确定要将用户「${uname}」的状态修改为「${statusText}」吗？该操作将写入后台审计日志。`,
        confirmText: `确认${statusText}`,
        danger: status !== 1,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/admin/users/${statusBtn.dataset.userId}/status`, "PUT", { status });
        flashTip(`已将用户「${uname}」设为${statusText}`, "success");
        window.location.reload();
      } catch {}
      return;
    }

    const coinBtn = e.target.closest(".js-adjust-coins");
    if (coinBtn) {
      const modalEl = document.getElementById("adminCoinModal");
      if (!modalEl) return;
      document.getElementById("coinTargetUserId").value = coinBtn.dataset.userId;
      document.getElementById("coinTargetUsername").textContent = coinBtn.dataset.username || "";
      document.getElementById("coinTargetBalance").textContent = `${coinBtn.dataset.coins || 0} 铜币`;
      document.getElementById("coinDeltaInput").value = "50";
      document.getElementById("coinReasonInput").value = "管理员活动奖励";
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const presetBtn = e.target.closest(".js-coin-preset");
    if (presetBtn) {
      const input = document.getElementById("coinDeltaInput");
      if (input) input.value = presetBtn.dataset.delta;
      return;
    }

    const saveRolesBtn = e.target.closest(".js-save-user-roles");
    if (saveRolesBtn) {
      const uid = saveRolesBtn.dataset.userId;
      const uname = saveRolesBtn.dataset.username || `#${uid}`;
      const ok = await showConfirmModal({
        title: "确认保存角色分配",
        message: `确定要更新用户「${uname}」的 RBAC 角色分配吗？变更将立即生效。`,
        confirmText: "保存分配",
        danger: false,
      });
      if (!ok) return;
      const box = document.querySelector(`.js-user-roles[data-user-id="${uid}"]`);
      const roleIDs = Array.from(box?.querySelectorAll(".js-role-chk:checked") || []).map((el) => Number(el.value));
      try {
        await apiFetch(`/api/v1/admin/users/${uid}/roles`, "PUT", { role_ids: roleIDs });
        flashTip("用户角色分配已保存", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const modBtn = e.target.closest(".js-mod-thread");
    if (modBtn) {
      const action = modBtn.dataset.action;
      if (action === "delete") {
        const title = modBtn.dataset.title || `#${modBtn.dataset.id}`;
        const ok = await showConfirmModal({
          title: "确认删除主题",
          message: `确定要删除主题《${title}》吗？删除后前台将不再可见，操作将记入审计日志。`,
          confirmText: "确认删除",
          danger: true,
        });
        if (!ok) return;
      }
      try {
        await apiFetch(`/api/v1/admin/threads/${modBtn.dataset.id}/moderate`, "POST", { action });
        flashTip("主题操作已生效并记录审计日志", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const delBoardBtn = e.target.closest(".js-delete-board");
    if (delBoardBtn) {
      const name = delBoardBtn.dataset.name || `#${delBoardBtn.dataset.id}`;
      const ok = await showConfirmModal({
        title: "确认删除版块",
        message: `确定要永久删除版块「${name}」吗？该操作不可恢复并会记入审计日志。`,
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/admin/boards/${delBoardBtn.dataset.id}`, "DELETE");
        flashTip(`版块「${name}」已删除`, "success");
        window.location.reload();
      } catch {}
      return;
    }

    const editBoardBtn = e.target.closest(".js-edit-board");
    if (editBoardBtn) {
      openAdminBoardModal({
        id: Number(editBoardBtn.dataset.id || 0),
        slug: editBoardBtn.dataset.slug || "",
        name: editBoardBtn.dataset.name || "",
        category: editBoardBtn.dataset.category || "",
        description: editBoardBtn.dataset.description || "",
        notice: editBoardBtn.dataset.notice || "",
        icon: editBoardBtn.dataset.icon || "bi-chat-square-text",
        tone: editBoardBtn.dataset.tone || "node-blue",
        sort: Number(editBoardBtn.dataset.sort || 100),
        isHidden: editBoardBtn.dataset.hidden === "1",
      });
      return;
    }

    const editCatBtn = e.target.closest(".js-edit-category");
    if (editCatBtn) {
      openAdminCategoryModal({
        id: Number(editCatBtn.dataset.id || 0),
        code: editCatBtn.dataset.code || "",
        name: editCatBtn.dataset.name || "",
        showOnHome: editCatBtn.dataset.showHome === "1",
        sort: Number(editCatBtn.dataset.sort || 50),
        isActive: editCatBtn.dataset.active === "1",
      });
      return;
    }

    const delCatBtn = e.target.closest(".js-delete-category");
    if (delCatBtn) {
      const name = delCatBtn.dataset.name || `#${delCatBtn.dataset.id}`;
      const ok = await showConfirmModal({
        title: "确认删除版块分类",
        message: `确定要永久删除分类「${name}」吗？`,
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/admin/board-categories/${delCatBtn.dataset.id}`, "DELETE");
        flashTip(`分类「${name}」已删除`, "success");
        window.location.reload();
      } catch {}
      return;
    }

    const pickIconBtn = e.target.closest(".js-pick-icon");
    if (pickIconBtn && document.getElementById("adminBoardModal")) {
      const icon = pickIconBtn.dataset.icon;
      document.getElementById("boardFieldIcon").value = icon;
      document.querySelectorAll("#boardIconPicker .js-pick-icon").forEach((b) => b.classList.toggle("active", b === pickIconBtn));
      syncBoardModalPreview();
      return;
    }

    const pickToneBtn = e.target.closest(".js-pick-tone");
    if (pickToneBtn && document.getElementById("adminBoardModal")) {
      const tone = pickToneBtn.dataset.tone;
      document.getElementById("boardFieldTone").value = tone;
      document.querySelectorAll("#boardTonePicker .js-pick-tone").forEach((b) => b.classList.toggle("active", b === pickToneBtn));
      syncBoardModalPreview();
      return;
    }

    const saveAdBtn = e.target.closest(".js-save-ad");
    if (saveAdBtn) {
      const row = saveAdBtn.closest(".js-ad-row");
      try {
        await apiFetch("/api/v1/admin/ads", "POST", {
          id: Number(row.dataset.id),
          slot_key: row.dataset.slotKey,
          title: row.querySelector(".js-ad-title").value.trim(),
          description: row.querySelector(".js-ad-desc").value.trim(),
          target_url: row.querySelector(".js-ad-url").value.trim(),
          cta_text: row.querySelector(".js-ad-cta").value.trim(),
          is_active: row.querySelector(".js-ad-active").checked,
        });
        flashTip("广告位配置已更新", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const saveShopItemBtn = e.target.closest(".js-save-shop-item");
    if (saveShopItemBtn) {
      const row = saveShopItemBtn.closest(".js-shop-item-row");
      try {
        await apiFetch("/api/v1/admin/shop/items", "POST", {
          id: Number(row.dataset.id),
          name: row.querySelector(".js-si-name").value.trim(),
          icon: row.dataset.icon,
          tone: row.dataset.tone,
          price: Number(row.querySelector(".js-si-price").value || 0),
          description: row.querySelector(".js-si-desc").value.trim(),
          config_json: row.querySelector(".js-si-config").value.trim(),
          sort_order: Number(row.querySelector(".js-si-sort").value || 100),
          is_active: row.querySelector(".js-si-active").checked,
        });
        flashTip("社区实用道具配置已更新", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const withdrawAnnBtn = e.target.closest(".js-withdraw-ann");
    if (withdrawAnnBtn) {
      const title = withdrawAnnBtn.dataset.title || `#${withdrawAnnBtn.dataset.id}`;
      const ok = await showConfirmModal({
        title: "确认撤回全站系统广播",
        message: `确定要撤回全站系统广播「${title}」吗？撤回后所有用户的通知列表与未读计数将立即同步移除该条消息。`,
        confirmText: "确认撤回",
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/admin/announcements/${withdrawAnnBtn.dataset.id}`, "DELETE");
        flashTip("全站系统广播已撤回", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const saveRolePermsBtn = e.target.closest(".js-save-role-perms");
    if (saveRolePermsBtn) {
      const roleID = saveRolePermsBtn.dataset.roleId;
      const roleName = saveRolePermsBtn.dataset.roleName || `#${roleID}`;
      const ok = await showConfirmModal({
        title: "确认更新权限节点",
        message: `确定要保存角色「${roleName}」的权限节点变更吗？所有持有该角色的成员权限将即时刷新。`,
        confirmText: "确认保存",
        danger: true,
      });
      if (!ok) return;
      const group = document.querySelector(`.js-role-perm-group[data-role-id="${roleID}"]`);
      const permIDs = Array.from(group?.querySelectorAll(".js-perm-chk:checked") || []).map((el) => Number(el.value));
      try {
        await apiFetch(`/api/v1/admin/rbac/roles/${roleID}/perms`, "PUT", { perm_ids: permIDs });
        flashTip("角色权限节点已更新，相关用户权限即时生效", "success");
        window.location.reload();
      } catch {}
    }
  });

  document.getElementById("adminCoinForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const uid = document.getElementById("coinTargetUserId").value;
    const delta = Number(document.getElementById("coinDeltaInput").value);
    const reason = document.getElementById("coinReasonInput").value.trim();
    if (!Number.isInteger(delta) || delta === 0) {
      showToast("请输入非零整数", "warning");
      return;
    }
    try {
      await apiFetch(`/api/v1/admin/users/${uid}/coins`, "POST", { delta, reason });
      bootstrap.Modal.getInstance(document.getElementById("adminCoinModal"))?.hide();
      flashTip("铜币调整成功，已写入流水与审计日志", "success");
      window.location.reload();
    } catch {}
  });

  function syncBoardModalPreview() {
    const icon = document.getElementById("boardFieldIcon")?.value || "bi-chat-square-text";
    const tone = document.getElementById("boardFieldTone")?.value || "node-blue";
    const name = document.getElementById("boardFieldName")?.value.trim() || "新版块名称";
    const desc = document.getElementById("boardFieldDesc")?.value.trim() || "版块简介将实时预览在这里";
    const iconBox = document.getElementById("boardModalIconPreview");
    if (iconBox) {
      iconBox.className = `forum-node-icon ${tone} flex-shrink-0`;
      iconBox.innerHTML = `<i class="bi ${icon}"></i>`;
    }
    const nameBox = document.getElementById("boardModalNamePreview");
    if (nameBox) nameBox.textContent = name;
    const descBox = document.getElementById("boardModalDescPreview");
    if (descBox) descBox.textContent = desc;
  }

  function openAdminBoardModal(b) {
    const modalEl = document.getElementById("adminBoardModal");
    if (!modalEl) return;
    const isEdit = b.id > 0;
    document.getElementById("adminBoardModalTitle").textContent = isEdit ? `编辑版块「${b.name}」` : "新增版块";
    document.getElementById("boardFieldId").value = String(b.id || 0);
    const slugEl = document.getElementById("boardFieldSlug");
    slugEl.value = b.slug || "";
    slugEl.readOnly = isEdit;
    document.getElementById("boardFieldName").value = b.name || "";
    const catSelect = document.getElementById("boardFieldCategory");
    if (catSelect) {
      catSelect.value = b.category || catSelect.options[0]?.value || "";
    }
    document.getElementById("boardFieldSort").value = String(b.sort ?? 100);
    document.getElementById("boardFieldVisible").checked = !b.isHidden;
    document.getElementById("boardFieldDesc").value = b.description || "";
    document.getElementById("boardFieldNotice").value = b.notice || "";
    document.getElementById("boardFieldIcon").value = b.icon || "bi-chat-square-text";
    document.getElementById("boardFieldTone").value = b.tone || "node-blue";

    const searchEl = document.getElementById("boardIconSearch");
    if (searchEl) {
      searchEl.value = "";
      modalEl.querySelectorAll(".js-icon-cell").forEach((c) => c.classList.remove("d-none"));
    }
    modalEl.querySelectorAll(".js-pick-icon").forEach((el) => el.classList.toggle("active", el.dataset.icon === b.icon));
    modalEl.querySelectorAll(".js-pick-tone").forEach((el) => el.classList.toggle("active", el.dataset.tone === b.tone));
    syncBoardModalPreview();
    bootstrap.Modal.getOrCreateInstance(modalEl).show();
  }

  document.getElementById("btnNewBoard")?.addEventListener("click", () => {
    openAdminBoardModal({
      id: 0,
      slug: "",
      name: "",
      category: "",
      description: "",
      notice: "",
      icon: "bi-chat-square-text",
      tone: "node-blue",
      sort: 100,
      isHidden: false,
    });
  });

  function openAdminCategoryModal(c) {
    const modalEl = document.getElementById("adminCategoryModal");
    if (!modalEl) return;
    const isEdit = c.id > 0;
    document.getElementById("adminCategoryModalTitle").textContent = isEdit ? `编辑分类「${c.name}」` : "新增版块分类";
    document.getElementById("catFieldId").value = String(c.id || 0);
    const codeEl = document.getElementById("catFieldCode");
    codeEl.value = c.code || "";
    codeEl.readOnly = isEdit;
    document.getElementById("catFieldName").value = c.name || "";
    document.getElementById("catFieldSort").value = String(c.sort ?? 50);
    document.getElementById("catFieldShowHome").checked = c.showOnHome !== false;
    document.getElementById("catFieldActive").checked = c.isActive !== false;
    bootstrap.Modal.getOrCreateInstance(modalEl).show();
  }

  document.getElementById("btnNewCategory")?.addEventListener("click", () => {
    openAdminCategoryModal({ id: 0, code: "", name: "", showOnHome: true, sort: 50, isActive: true });
  });

  document.getElementById("adminCategoryForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const id = Number(document.getElementById("catFieldId").value || 0);
    try {
      await apiFetch("/api/v1/admin/board-categories", "POST", {
        id,
        code: document.getElementById("catFieldCode").value.trim(),
        name: document.getElementById("catFieldName").value.trim(),
        show_on_home: document.getElementById("catFieldShowHome").checked,
        sort_order: Number(document.getElementById("catFieldSort").value || 50),
        is_active: document.getElementById("catFieldActive").checked,
      });
      bootstrap.Modal.getInstance(document.getElementById("adminCategoryModal"))?.hide();
      flashTip(id > 0 ? "分类配置已更新" : "新分类已创建", "success");
      window.location.reload();
    } catch {}
  });

  document.getElementById("adminBoardSearch")?.addEventListener("input", (e) => {
    const kw = e.target.value.trim().toLowerCase();
    document.querySelectorAll("#adminBoardsTbody .js-board-item").forEach((row) => {
      const text = (row.dataset.search || "").toLowerCase();
      row.classList.toggle("d-none", Boolean(kw && !text.includes(kw)));
    });
  });

  document.getElementById("boardFieldName")?.addEventListener("input", syncBoardModalPreview);
  document.getElementById("boardFieldDesc")?.addEventListener("input", syncBoardModalPreview);

  document.getElementById("boardIconSearch")?.addEventListener("input", (e) => {
    const kw = e.target.value.trim().toLowerCase();
    document.querySelectorAll("#boardIconPicker .js-icon-cell").forEach((cell) => {
      const label = (cell.dataset.label || "").toLowerCase();
      cell.classList.toggle("d-none", Boolean(kw && !label.includes(kw)));
    });
  });

  document.getElementById("adminBoardForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const id = Number(document.getElementById("boardFieldId").value || 0);
    try {
      await apiFetch("/api/v1/admin/boards", "POST", {
        id,
        slug: document.getElementById("boardFieldSlug").value.trim(),
        name: document.getElementById("boardFieldName").value.trim(),
        category: document.getElementById("boardFieldCategory").value,
        description: document.getElementById("boardFieldDesc").value.trim(),
        notice: document.getElementById("boardFieldNotice").value.trim(),
        icon: document.getElementById("boardFieldIcon").value,
        tone: document.getElementById("boardFieldTone").value,
        sort_order: Number(document.getElementById("boardFieldSort").value || 100),
        is_hidden: !document.getElementById("boardFieldVisible").checked,
      });
      bootstrap.Modal.getInstance(document.getElementById("adminBoardModal"))?.hide();
      flashTip(id > 0 ? "版块配置已更新" : "新版块创建成功", "success");
      window.location.reload();
    } catch {}
  });

  document.getElementById("adminAchievementForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const id = Number(fd.get("id") || 0);
    try {
      await apiFetch("/api/v1/admin/achievements", "POST", {
        id,
        code: String(fd.get("code") || "").trim(),
        name: String(fd.get("name") || "").trim(),
        description: String(fd.get("description") || "").trim(),
        icon: String(fd.get("icon") || "/static/medals/medal-patron.svg").trim(),
        tone: String(fd.get("tone") || "medal-gold").trim(),
        metric: String(fd.get("metric") || "manual").trim(),
        threshold: Number(fd.get("threshold") || 1),
        sort_order: Number(fd.get("sort_order") || 100),
        is_active: document.getElementById("achFieldActive")?.checked ?? true,
      });
      flashTip(id > 0 ? "荣誉成就配置已更新" : "新荣誉成就已创建", "success");
      window.location.reload();
    } catch {}
  });

  document.getElementById("adminShopItemForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    try {
      await apiFetch("/api/v1/admin/shop/items", "POST", {
        id: Number(fd.get("id") || 0),
        name: String(fd.get("name") || "").trim(),
        icon: String(fd.get("icon") || ""),
        tone: String(fd.get("tone") || ""),
        price: Number(fd.get("price") || 0),
        description: String(fd.get("description") || "").trim(),
        config_json: String(fd.get("config_json") || "{}").trim(),
        sort_order: Number(fd.get("sort_order") || 100),
        is_active: document.getElementById("siFieldActive")?.checked ?? true,
      });
      flashTip("社区道具配置已更新", "success");
      window.location.reload();
    } catch {}
  });

  document.getElementById("sysMsgScope")?.addEventListener("change", (e) => {
    const isUser = e.target.value === "user";
    const wrap = document.getElementById("sysMsgTargetWrap");
    const input = document.getElementById("sysMsgTargetUser");
    if (wrap) wrap.classList.toggle("d-none", !isUser);
    if (input) input.required = isUser;
  });

  document.getElementById("sysMsgContent")?.addEventListener("input", (e) => {
    const counter = document.getElementById("sysMsgContentCount");
    if (counter) counter.textContent = `${e.target.value.length} / 500`;
  });

  document.getElementById("adminSendSysMsgForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const scope = String(fd.get("scope") || "all");
    const targetUsername = String(fd.get("target_username") || "").trim();
    const title = String(fd.get("title") || "").trim();
    const content = String(fd.get("content") || "").trim();
    const link = String(fd.get("link") || "").trim();

    if (scope === "user" && !targetUsername) {
      showToast("请输入目标用户名", "warning");
      return;
    }
    const ok = await showConfirmModal({
      title: scope === "all" ? "确认发送全站系统广播" : "确认发送定向系统消息",
      message:
        scope === "all"
          ? `确定要向全站用户广播系统消息「${title}」吗？`
          : `确定要向用户「${targetUsername}」发送系统消息「${title}」吗？`,
      confirmText: "确认发送",
      danger: false,
    });
    if (!ok) return;

    try {
      await apiFetch("/api/v1/admin/announcements", "POST", {
        scope,
        target_username: targetUsername,
        title,
        content,
        link,
      });
      flashTip(scope === "all" ? "全站系统广播已推送" : `已向「${targetUsername}」发送系统消息`, "success");
      window.location.reload();
    } catch {}
  });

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
    }
    ta.focus();
    ta.dispatchEvent(new Event("input", { bubbles: true }));
  }

  function setTplModalIcon(icon) {
    const val = icon || "bi-file-earmark-text";
    const input = document.getElementById("tplModalIcon");
    if (input) input.value = val;
    document.querySelectorAll("#tplIconGrid .js-tpl-icon-pick").forEach((btn) => {
      const matched = btn.dataset.icon === val;
      btn.classList.toggle("forum-btn-primary", matched);
      btn.classList.toggle("forum-btn-ghost", !matched);
    });
  }

  document.getElementById("adminPostTemplateForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    try {
      await apiFetch("/api/v1/admin/templates", "POST", {
        id: Number(form.querySelector("#tplModalId").value || 0),
        code: form.querySelector("#tplModalCode").value.trim(),
        name: form.querySelector("#tplModalName").value.trim(),
        icon: form.querySelector("#tplModalIcon").value.trim(),
        title_hint: form.querySelector("#tplModalTitleHint").value.trim(),
        content_md: form.querySelector("#tplModalContent").value,
        sort_order: Number(form.querySelector("#tplModalSort").value || 50),
        is_active: form.querySelector("#tplModalActive").checked,
      });
      flashTip("发帖模板已保存", "success");
      window.location.reload();
    } catch {}
  });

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
        const ok = await showConfirmModal(`当前正文已有内容，确定使用「${label}」模板替换吗？`, {
          title: "套用发帖模板",
          confirmText: "确认替换",
        });
        if (!ok) return;
      }
      fill();
      return;
    }

    // 后台：发帖模板新增 / 编辑 / 删除 / 图标选择
    const newTplBtn = e.target.closest(".js-new-post-tpl");
    if (newTplBtn) {
      const modalEl = document.getElementById("adminPostTemplateModal");
      if (!modalEl) return;
      document.getElementById("adminPostTemplateModalTitle").innerHTML = '<i class="bi bi-file-earmark-text me-1 text-primary"></i>新增发帖模板';
      document.getElementById("tplModalId").value = "0";
      document.getElementById("tplModalName").value = "";
      const codeEl = document.getElementById("tplModalCode");
      codeEl.value = "";
      codeEl.readOnly = false;
      document.getElementById("tplModalSort").value = "50";
      document.getElementById("tplModalActive").checked = true;
      document.getElementById("tplModalTitleHint").value = "";
      document.getElementById("tplModalContent").value = "";
      setTplModalIcon("bi-file-earmark-text");
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const editTplBtn = e.target.closest(".js-edit-post-tpl");
    if (editTplBtn) {
      const modalEl = document.getElementById("adminPostTemplateModal");
      if (!modalEl) return;
      document.getElementById("adminPostTemplateModalTitle").innerHTML = '<i class="bi bi-pencil-square me-1 text-primary"></i>编辑发帖模板';
      document.getElementById("tplModalId").value = editTplBtn.dataset.id || "0";
      document.getElementById("tplModalName").value = editTplBtn.dataset.name || "";
      const codeEl = document.getElementById("tplModalCode");
      codeEl.value = editTplBtn.dataset.code || "";
      codeEl.readOnly = true;
      document.getElementById("tplModalSort").value = editTplBtn.dataset.sort || "50";
      document.getElementById("tplModalActive").checked = editTplBtn.dataset.active === "1";
      document.getElementById("tplModalTitleHint").value = editTplBtn.dataset.titleHint || "";
      document.getElementById("tplModalContent").value = editTplBtn.dataset.content || "";
      setTplModalIcon(editTplBtn.dataset.icon || "bi-file-earmark-text");
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const pickTplIcon = e.target.closest(".js-tpl-icon-pick");
    if (pickTplIcon) {
      setTplModalIcon(pickTplIcon.dataset.icon);
      return;
    }

    const delTplBtn = e.target.closest(".js-delete-post-tpl");
    if (delTplBtn) {
      const ok = await showConfirmModal(`确定删除发帖模板「${delTplBtn.dataset.name || ""}」吗？`, {
        title: "删除发帖模板",
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/admin/templates/${delTplBtn.dataset.id}`, "DELETE");
        flashTip("发帖模板已删除", "success");
        window.location.reload();
      } catch {}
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

    // Admin resolve report
    const resolveRepBtn = e.target.closest(".js-resolve-report");
    if (resolveRepBtn) {
      const action = resolveRepBtn.dataset.action;
      const summary = resolveRepBtn.dataset.summary || `#${resolveRepBtn.dataset.id}`;
      const isDelete = action === "delete_target";
      const ok = await showConfirmModal({
        title: isDelete ? "确认删帖并结案" : "确认驳回举报",
        message: isDelete
          ? `确定要软删除被举报内容「${summary}」并向举报人发送处理结果吗？`
          : `确定要驳回对「${summary}」的举报并通知举报人吗？`,
        confirmText: isDelete ? "确认删帖" : "确认驳回",
        danger: isDelete,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/admin/reports/${resolveRepBtn.dataset.id}/resolve`, "POST", { action });
        flashTip(isDelete ? "已删帖结案并通知举报人" : "已驳回举报并通知举报人", "success");
        window.location.reload();
      } catch {}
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

  // Admin site icon picker & custom Logo / Favicon upload
  (() => {
    const logoHidden = document.getElementById("cfgSiteLogo");
    const favHidden = document.getElementById("cfgSiteFavicon");
    const logoPreview = document.getElementById("previewSiteLogo");
    const favPreview = document.getElementById("previewSiteFavicon");
    const resetFavBtn = document.getElementById("btnResetSiteFavicon");
    if (!logoHidden) return;

    function syncFaviconPreview() {
      const effectiveFav = favHidden?.value || logoHidden.value || "/static/icons/site-1.svg";
      if (favPreview) favPreview.src = effectiveFav;
      resetFavBtn?.classList.toggle("d-none", !(favHidden && favHidden.value));
    }

    document.querySelectorAll("#siteIconPicker .js-pick-site-icon").forEach((btn) => {
      btn.addEventListener("click", () => {
        const path = btn.dataset.path || "";
        logoHidden.value = path;
        if (logoPreview) logoPreview.src = path;
        document.querySelectorAll("#siteIconPicker .js-pick-site-icon").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        syncFaviconPreview();
      });
    });

    async function uploadBrandAsset(file) {
      if (!file) return "";
      if (file.size > 1024 * 1024) {
        showToast("图标文件不能超过 1MB", "warning");
        return "";
      }
      const fd = new FormData();
      fd.append("file", file);
      showToast("正在上传图标...", "info");
      try {
        const resp = await fetch("/api/v1/admin/settings/brand-upload", {
          method: "POST",
          headers: { "X-CSRF-Token": csrfToken },
          body: fd,
        });
        const json = await resp.json().catch(() => ({ code: resp.status, message: "上传失败" }));
        if (!resp.ok || json.code !== 0) {
          showToast(json.message || "图标上传失败", "error");
          return "";
        }
        showToast("图标已上传，点击底部「保存站点设置」即可全站生效", "success");
        return json.data?.url || "";
      } catch {
        showToast("图标上传失败，请稍后重试", "error");
        return "";
      }
    }

    const logoInput = document.getElementById("uploadSiteLogoInput");
    document.getElementById("btnUploadSiteLogo")?.addEventListener("click", () => {
      if (!logoInput) return;
      logoInput.value = "";
      logoInput.click();
    });
    logoInput?.addEventListener("change", async () => {
      const url = await uploadBrandAsset(logoInput.files?.[0]);
      if (!url) return;
      logoHidden.value = url;
      if (logoPreview) logoPreview.src = url;
      document.querySelectorAll("#siteIconPicker .js-pick-site-icon").forEach((b) => b.classList.remove("active"));
      syncFaviconPreview();
    });

    const favInput = document.getElementById("uploadSiteFaviconInput");
    document.getElementById("btnUploadSiteFavicon")?.addEventListener("click", () => {
      if (!favInput) return;
      favInput.value = "";
      favInput.click();
    });
    favInput?.addEventListener("change", async () => {
      const url = await uploadBrandAsset(favInput.files?.[0]);
      if (!url) return;
      if (favHidden) favHidden.value = url;
      syncFaviconPreview();
    });

    resetFavBtn?.addEventListener("click", () => {
      if (favHidden) favHidden.value = "";
      syncFaviconPreview();
      showToast("已恢复自动复用站点 Logo，请记得点击保存", "info");
    });
  })();

  // Admin theme palette live preview picker
  document.querySelectorAll("#adminPalettePicker .js-pick-palette").forEach((btn) => {
    btn.addEventListener("click", () => {
      const pal = btn.dataset.palette || "warm-teal";
      const hidden = document.getElementById("cfgThemePalette");
      if (hidden) hidden.value = pal;
      document.documentElement.setAttribute("data-palette", pal);
      document.querySelectorAll("#adminPalettePicker .js-pick-palette").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
    });
  });

  // Admin save site settings
  document.getElementById("adminSiteSettingsForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    try {
      await apiFetch("/api/v1/admin/settings", "POST", {
        site_name: String(fd.get("site_name") || "").trim(),
        site_description: String(fd.get("site_description") || "").trim(),
        site_keywords: String(fd.get("site_keywords") || "").trim(),
        site_since: String(fd.get("site_since") || "").trim(),
        site_announcement: String(fd.get("site_announcement") || "").trim(),
        post_coins: Number(fd.get("post_coins") || 10),
        reply_coins: Number(fd.get("reply_coins") || 2),
        checkin_coins: Number(fd.get("checkin_coins") || 5),
        streak_7_bonus: Number(fd.get("streak_7_bonus") || 20),
        avatar_upload_coins: Number(fd.get("avatar_upload_coins") || 0),
        cover_upload_coins: Number(fd.get("cover_upload_coins") || 0),
        theme_palette: String(fd.get("theme_palette") || "warm-teal"),
        default_theme: String(fd.get("default_theme") || "light"),
        page_size: Number(fd.get("page_size") || 20),
        site_logo: String(fd.get("site_logo") || "").trim(),
        site_favicon: String(fd.get("site_favicon") || "").trim(),
        icp_number: String(fd.get("icp_number") || "").trim(),
        custom_head_html: String(fd.get("custom_head_html") || "").trim(),
        footer_text: String(fd.get("footer_text") || "").trim(),
      });
      flashTip("站点设置已保存并立即生效", "success");
      window.location.reload();
    } catch {}
  });

  // Admin save security & risk control settings
  document.getElementById("adminSecurityForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    try {
      await apiFetch("/api/v1/admin/security", "POST", {
        allow_register: document.getElementById("cfgAllowRegister")?.checked || false,
        require_invite_code: document.getElementById("cfgRequireInvite")?.checked || false,
        sensitive_mode: String(fd.get("sensitive_mode") || "block"),
        sensitive_words: String(fd.get("sensitive_words") || ""),
      });
      flashTip("安全与风控设置已保存并立即生效", "success");
      window.location.reload();
    } catch {}
  });

  // Admin user levels configuration modal
  (() => {
    const modalEl = document.getElementById("adminLevelModal");
    const formEl = document.getElementById("adminLevelForm");
    if (!modalEl || !formEl) return;

    const previewEl = document.getElementById("lvBadgePreview");
    const toneInput = document.getElementById("lvFieldTone");
    const nameInput = document.getElementById("lvFieldName");
    const levelInput = document.getElementById("lvFieldLevel");

    function syncLevelPreview() {
      const lv = levelInput?.value || "1";
      const name = (nameInput?.value || "").trim() || "等级称号";
      const tone = toneInput?.value || "lv-slate";
      const styleForm = document.getElementById("adminLevelStyleForm");
      const variant = styleForm?.dataset.variant || "soft";
      const shape = styleForm?.dataset.shape || "rounded";
      const icon = styleForm?.dataset.icon || "none";
      if (previewEl) {
        const cls = ["forum-lv-badge", tone];
        if (variant !== "soft") cls.push("lv-var-" + variant);
        if (shape !== "rounded") cls.push("lv-shape-" + shape);
        previewEl.className = cls.join(" ");
        const iconHtml = icon && icon !== "none" ? `<i class="bi ${escHTML(icon)} me-1"></i>` : "";
        previewEl.innerHTML = `${iconHtml}${escHTML(`LV${lv} ${name}`)}`;
      }
      document.querySelectorAll("#levelTonePicker .js-pick-level-tone").forEach((b) => {
        b.classList.toggle("active", b.dataset.tone === tone);
      });
    }

    document.querySelectorAll("#levelTonePicker .js-pick-level-tone").forEach((btn) => {
      btn.addEventListener("click", () => {
        if (toneInput) toneInput.value = btn.dataset.tone || "lv-slate";
        syncLevelPreview();
      });
    });

    nameInput?.addEventListener("input", syncLevelPreview);

    document.querySelectorAll(".js-edit-level").forEach((btn) => {
      btn.addEventListener("click", () => {
        const lv = btn.dataset.level || "1";
        document.getElementById("adminLevelModalTitle").textContent = `编辑 LV${lv} 等级配置`;
        if (levelInput) levelInput.value = lv;
        if (nameInput) nameInput.value = btn.dataset.name || "";
        const repInput = document.getElementById("lvFieldMinRep");
        repInput.value = btn.dataset.minRep || "0";
        repInput.readOnly = lv === "1";
        if (toneInput) toneInput.value = btn.dataset.tone || "lv-slate";
        document.getElementById("lvFieldAvatarDisc").value = btn.dataset.avatarDiscount || "100";
        document.getElementById("lvFieldCoverDisc").value = btn.dataset.coverDiscount || "100";
        document.getElementById("lvFieldCheckin").value = btn.dataset.checkinBonus || "0";
        syncLevelPreview();
        bootstrap.Modal.getOrCreateInstance(modalEl).show();
      });
    });

    formEl.addEventListener("submit", async (e) => {
      e.preventDefault();
      const fd = new FormData(formEl);
      try {
        await apiFetch("/api/v1/admin/levels", "POST", {
          level: Number(fd.get("level") || 1),
          name: String(fd.get("name") || "").trim(),
          min_reputation: Number(fd.get("min_reputation") || 0),
          tone: String(fd.get("tone") || "lv-slate"),
          avatar_discount: Number(fd.get("avatar_discount") || 100),
          cover_discount: Number(fd.get("cover_discount") || 100),
          checkin_bonus_coins: Number(fd.get("checkin_bonus_coins") || 0),
        });
        flashTip("等级与权益配置已保存并立即生效", "success");
        window.location.reload();
      } catch {}
    });
  })();

  // Visual color dropdown picker (admin tone dropdowns)
  document.addEventListener("click", (e) => {
    const item = e.target.closest(".js-tone-dd-item");
    if (!item) return;
    const dd = item.closest(".js-tone-dd");
    if (!dd) return;
    const tone = item.dataset.tone || "";
    const label = item.dataset.label || "";
    const valInput = dd.querySelector(".js-tone-dd-val");
    const curSlot = dd.querySelector(".js-tone-dd-current");
    if (valInput) valInput.value = tone;
    if (curSlot) {
      curSlot.innerHTML = `<span class="forum-medal-pill ${tone}"><i class="bi bi-circle-fill" style="font-size:7px;"></i>${label}</span>`;
    }
  });

  // Admin create / edit achievement modal
  (() => {
    const modalEl = document.getElementById("adminAchievementModal");
    if (!modalEl) return;
    const titleEl = document.getElementById("adminAchModalTitle");
    const previewEl = document.getElementById("achModalPreview");
    const pedestalEl = document.getElementById("achModalPedestal");
    const idInput = document.getElementById("achFieldId");
    const codeInput = document.getElementById("achFieldCode");
    const nameInput = document.getElementById("achFieldName");
    const descInput = document.getElementById("achFieldDesc");
    const metricInput = document.getElementById("achFieldMetric");
    const thresholdInput = document.getElementById("achFieldThreshold");
    const sortInput = document.getElementById("achFieldSort");
    const activeInput = document.getElementById("achFieldActive");
    const toneInput = document.getElementById("achFieldTone");
    const iconInput = document.getElementById("achFieldIcon");
    const searchInput = document.getElementById("achIconSearch");
    const customURLInput = document.getElementById("achCustomIconURL");
    const customTextInput = document.getElementById("achCustomTextInput");
    const fileInput = document.getElementById("achCustomIconFile");
    const uploadBtn = document.getElementById("btnUploadAchIcon");

    const isImageIcon = (v) => /^(\/|https?:\/\/)/i.test(v || "");
    const isBiIcon = (v) => /^bi-[a-z0-9-]+$/i.test(v || "");

    function switchAchIconMode(mode) {
      document.querySelectorAll("#achIconModeTabs .js-ach-mode-tab").forEach((b) => {
        b.classList.toggle("active", b.dataset.mode === mode);
      });
      document.getElementById("achPaneSvg")?.classList.toggle("d-none", mode !== "svg");
      document.getElementById("achPaneUpload")?.classList.toggle("d-none", mode !== "upload");
      document.getElementById("achPaneBi")?.classList.toggle("d-none", mode !== "bi");
      searchInput?.classList.toggle("d-none", mode !== "bi");
    }

    function renderAchIconMarkup(icon, large) {
      const safe = escHTML(icon);
      if (isImageIcon(icon)) return `<img src="${safe}" alt="">`;
      if (isBiIcon(icon)) return `<i class="bi ${safe}"></i>`;
      return `<span class="${large ? "forum-medal-emoji-lg" : ""}">${safe || "🏆"}</span>`;
    }

    function syncAchPreview() {
      const name = (nameInput?.value || "").trim() || "新荣誉成就";
      const tone = toneInput?.value || "medal-gold";
      const icon = (iconInput?.value || "").trim() || "/static/medals/medal-patron.svg";
      const styleForm = document.getElementById("adminAchStyleForm");
      const variant = styleForm?.dataset.variant || "soft";
      const shape = styleForm?.dataset.shape || "pill";
      const showIcon = styleForm ? styleForm.dataset.showIcon !== "0" : true;
      const shimmer = styleForm?.dataset.shimmer === "1";
      if (previewEl) {
        const cls = ["forum-medal-pill", tone];
        if (variant !== "soft") cls.push("medal-var-" + variant);
        if (shape !== "pill") cls.push("medal-shape-" + shape);
        if (shimmer && tone === "medal-gold") cls.push("medal-shimmer");
        previewEl.className = cls.join(" ");
        previewEl.innerHTML = `${showIcon ? `<span class="forum-medal-pill-icon">${renderAchIconMarkup(icon, false)}</span>` : ""}<span>${escHTML(name)}</span>`;
      }
      if (pedestalEl) {
        const pedTone = tone.startsWith("medal-") ? "pedestal-" + tone.slice(6) : "pedestal-gold";
        pedestalEl.className = `forum-medal-pedestal ${pedTone}`;
        pedestalEl.innerHTML = renderAchIconMarkup(icon, true);
      }
      document.querySelectorAll("#achTonePicker .js-pick-ach-tone").forEach((b) => {
        b.classList.toggle("active", b.dataset.tone === tone);
      });
      document.querySelectorAll("#achPaneSvg .js-pick-ach-icon, #achIconPicker .js-pick-ach-icon").forEach((b) => {
        b.classList.toggle("active", b.dataset.icon === icon);
      });
    }

    function openAchModal(data) {
      const isEdit = Number(data.id || 0) > 0;
      const iconVal = data.icon || "/static/medals/medal-patron.svg";
      if (titleEl) {
        titleEl.innerHTML = isEdit
          ? '<i class="bi bi-pencil-square me-1 text-primary"></i>编辑荣誉成就'
          : '<i class="bi bi-trophy me-1 text-warning"></i>新增荣誉成就';
      }
      if (idInput) idInput.value = String(data.id || 0);
      if (codeInput) {
        codeInput.value = data.code || "";
        codeInput.readOnly = isEdit;
      }
      if (nameInput) nameInput.value = data.name || "";
      if (descInput) descInput.value = data.desc || "";
      if (metricInput) metricInput.value = data.metric || "threads_count";
      if (thresholdInput) thresholdInput.value = String(data.threshold ?? 1);
      if (sortInput) sortInput.value = String(data.sort ?? 100);
      if (activeInput) activeInput.checked = data.active !== "0";
      if (toneInput) toneInput.value = data.tone || "medal-gold";
      if (iconInput) iconInput.value = iconVal;
      if (customURLInput) customURLInput.value = isImageIcon(iconVal) ? iconVal : "";
      if (customTextInput) customTextInput.value = !isImageIcon(iconVal) ? iconVal : "";
      if (searchInput) {
        searchInput.value = "";
        document.querySelectorAll("#achIconPicker .js-ach-icon-cell").forEach((c) => c.classList.remove("d-none"));
      }
      if (iconVal.startsWith("/static/medals/")) {
        switchAchIconMode("svg");
      } else if (isImageIcon(iconVal)) {
        switchAchIconMode("upload");
      } else {
        switchAchIconMode("bi");
      }
      syncAchPreview();
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
    }

    document.querySelector(".js-new-achievement")?.addEventListener("click", () => openAchModal({}));

    document.querySelectorAll(".js-edit-achievement").forEach((btn) => {
      btn.addEventListener("click", () => {
        openAchModal({
          id: btn.dataset.id,
          code: btn.dataset.code,
          name: btn.dataset.name,
          desc: btn.dataset.desc,
          icon: btn.dataset.icon,
          tone: btn.dataset.tone,
          metric: btn.dataset.metric,
          threshold: btn.dataset.threshold,
          sort: btn.dataset.sort,
          active: btn.dataset.active,
        });
      });
    });

    document.querySelectorAll(".js-delete-achievement").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const ok = await showConfirmModal(`确定删除荣誉成就「${btn.dataset.name || ""}」吗？`, {
          title: "删除荣誉成就",
          confirmText: "确认删除",
          danger: true,
        });
        if (!ok) return;
        try {
          await apiFetch(`/api/v1/admin/achievements/${btn.dataset.id}`, "DELETE");
          flashTip("荣誉成就已删除", "success");
          window.location.reload();
        } catch {}
      });
    });

    nameInput?.addEventListener("input", syncAchPreview);

    document.querySelectorAll("#achIconModeTabs .js-ach-mode-tab").forEach((btn) => {
      btn.addEventListener("click", () => switchAchIconMode(btn.dataset.mode || "svg"));
    });

    document.querySelectorAll("#achTonePicker .js-pick-ach-tone").forEach((btn) => {
      btn.addEventListener("click", () => {
        if (toneInput) toneInput.value = btn.dataset.tone || "medal-gold";
        syncAchPreview();
      });
    });

    document.querySelectorAll("#achPaneSvg .js-pick-ach-icon, #achIconPicker .js-pick-ach-icon").forEach((btn) => {
      btn.addEventListener("click", () => {
        const v = btn.dataset.icon || "/static/medals/medal-patron.svg";
        if (iconInput) iconInput.value = v;
        if (isImageIcon(v) && customURLInput) customURLInput.value = v;
        if (!isImageIcon(v) && customTextInput) customTextInput.value = v;
        syncAchPreview();
      });
    });

    customURLInput?.addEventListener("input", () => {
      const v = customURLInput.value.trim();
      if (v && iconInput) {
        iconInput.value = v;
        syncAchPreview();
      }
    });

    customTextInput?.addEventListener("input", () => {
      const v = customTextInput.value.trim();
      if (v && iconInput) {
        iconInput.value = v;
        syncAchPreview();
      }
    });

    uploadBtn?.addEventListener("click", () => fileInput?.click());
    fileInput?.addEventListener("change", async () => {
      const file = fileInput.files?.[0];
      if (!file) return;
      const fd = new FormData();
      fd.append("file", file);
      uploadBtn.disabled = true;
      const origTxt = uploadBtn.textContent;
      uploadBtn.textContent = "上传中...";
      try {
        const res = await fetch("/api/v1/admin/achievements/upload", {
          method: "POST",
          headers: { "X-CSRF-Token": csrfToken },
          body: fd,
        });
        const data = await res.json();
        if (!res.ok || data.code !== 0) {
          throw new Error(data.message || "上传失败");
        }
        const url = data.data?.url || "";
        if (url) {
          if (iconInput) iconInput.value = url;
          if (customURLInput) customURLInput.value = url;
          syncAchPreview();
          showToast("自定义成就图标已上传", "success");
        }
      } catch (err) {
        showToast(err.message || "上传失败", "danger");
      } finally {
        uploadBtn.disabled = false;
        uploadBtn.textContent = origTxt;
        fileInput.value = "";
      }
    });

    searchInput?.addEventListener("input", () => {
      const kw = searchInput.value.trim().toLowerCase();
      document.querySelectorAll("#achIconPicker .js-ach-icon-cell").forEach((cell) => {
        const label = (cell.dataset.label || "").toLowerCase();
        cell.classList.toggle("d-none", kw !== "" && !label.includes(kw));
      });
    });
  })();

  // Admin edit shop item modal (with visual style configurator for custom_role)
  (() => {
    const shopItemModalEl = document.getElementById("adminShopItemModal");
    if (!shopItemModalEl) return;
    const configInput = document.getElementById("siFieldConfig");
    const rawConfigWrap = document.getElementById("siRawConfigWrap");
    const rolePanel = document.getElementById("siRoleStylePanel");
    const modeSelect = document.getElementById("siRoleStyleMode");
    const minLenInput = document.getElementById("siRoleMinLen");
    const maxLenInput = document.getElementById("siRoleMaxLen");
    const glowCheck = document.getElementById("siRoleGlow");
    const previewEl = document.getElementById("siRoleStylePreview");

    const roleState = {
      min_len: 2,
      max_len: 8,
      style_mode: "auto",
      tone: "role-indigo",
      icon: "auto",
      shape: "rounded",
      glow: true,
    };

    const syncRoleUI = () => {
      if (modeSelect) modeSelect.value = roleState.style_mode;
      if (minLenInput) minLenInput.value = String(roleState.min_len);
      if (maxLenInput) maxLenInput.value = String(roleState.max_len);
      if (glowCheck) glowCheck.checked = !!roleState.glow;

      document.querySelectorAll(".js-pick-role-tone").forEach((b) => {
        b.classList.toggle("active", b.dataset.tone === roleState.tone);
      });
      document.querySelectorAll(".js-pick-role-icon").forEach((b) => {
        const active = b.dataset.icon === roleState.icon;
        b.classList.toggle("forum-btn-primary", active);
        b.classList.toggle("forum-btn-ghost", !active);
      });
      document.querySelectorAll(".js-pick-role-shape").forEach((b) => {
        const active = b.dataset.shape === roleState.shape;
        b.classList.toggle("forum-btn-primary", active);
        b.classList.toggle("forum-btn-ghost", !active);
      });

      if (previewEl) {
        const classes = ["forum-role-tag", roleState.tone];
        if (roleState.shape === "pill") classes.push("role-shape-pill");
        if (roleState.shape === "square") classes.push("role-shape-square");
        if (roleState.glow) classes.push("role-tier-high");
        previewEl.className = classes.join(" ");
        const iconCls = roleState.icon === "auto" ? "bi-stars" : (roleState.icon === "none" ? "" : roleState.icon);
        previewEl.innerHTML = `${iconCls ? `<i class="bi ${escHTML(iconCls)}"></i>` : ""}<span>头衔预览</span>`;
      }
      if (configInput && document.getElementById("siFieldCode")?.value === "custom_role") {
        configInput.value = JSON.stringify(roleState);
      }
    };

    modeSelect?.addEventListener("change", () => {
      roleState.style_mode = modeSelect.value || "auto";
      syncRoleUI();
    });
    minLenInput?.addEventListener("input", () => {
      roleState.min_len = Math.max(1, Number(minLenInput.value) || 2);
      syncRoleUI();
    });
    maxLenInput?.addEventListener("input", () => {
      roleState.max_len = Math.max(roleState.min_len, Number(maxLenInput.value) || 8);
      syncRoleUI();
    });
    glowCheck?.addEventListener("change", () => {
      roleState.glow = glowCheck.checked;
      syncRoleUI();
    });
    document.querySelectorAll(".js-pick-role-tone").forEach((b) => {
      b.addEventListener("click", () => {
        roleState.tone = b.dataset.tone || "role-indigo";
        syncRoleUI();
      });
    });
    document.querySelectorAll(".js-pick-role-icon").forEach((b) => {
      b.addEventListener("click", () => {
        roleState.icon = b.dataset.icon || "auto";
        syncRoleUI();
      });
    });
    document.querySelectorAll(".js-pick-role-shape").forEach((b) => {
      b.addEventListener("click", () => {
        roleState.shape = b.dataset.shape || "rounded";
        syncRoleUI();
      });
    });

    document.querySelectorAll(".js-edit-shop-item").forEach((btn) => {
      btn.addEventListener("click", () => {
        const code = btn.dataset.code || "";
        document.getElementById("siFieldId").value = btn.dataset.id || "";
        document.getElementById("siFieldCode").value = code;
        document.getElementById("siFieldName").value = btn.dataset.name || "";
        document.getElementById("siFieldDesc").value = btn.dataset.desc || "";
        document.getElementById("siFieldPrice").value = btn.dataset.price || "0";
        document.getElementById("siFieldSort").value = btn.dataset.sort || "100";
        document.getElementById("siFieldIcon").value = btn.dataset.icon || "";
        document.getElementById("siFieldTone").value = btn.dataset.tone || "";
        configInput.value = btn.dataset.config || "{}";
        document.getElementById("siFieldActive").checked = btn.dataset.active === "1";

        const isCustomRole = code === "custom_role";
        rolePanel?.classList.toggle("d-none", !isCustomRole);
        rawConfigWrap?.classList.toggle("d-none", isCustomRole);
        if (isCustomRole) {
          let parsed = {};
          try { parsed = JSON.parse(btn.dataset.config || "{}"); } catch {}
          roleState.min_len = Number(parsed.min_len) || 2;
          roleState.max_len = Number(parsed.max_len) || 8;
          roleState.style_mode = parsed.style_mode || "auto";
          roleState.tone = parsed.tone || "role-indigo";
          roleState.icon = parsed.icon || "auto";
          roleState.shape = parsed.shape || "rounded";
          roleState.glow = typeof parsed.glow === "boolean" ? parsed.glow : true;
          syncRoleUI();
        }
        bootstrap.Modal.getOrCreateInstance(shopItemModalEl).show();
      });
    });
  })();

  // Admin global level badge style configurator
  (() => {
    const form = document.getElementById("adminLevelStyleForm");
    if (!form) return;
    const state = {
      variant: form.dataset.variant || "soft",
      shape: form.dataset.shape || "rounded",
      icon: form.dataset.icon || "none",
      compact_name: form.dataset.compactName === "1",
    };
    const compactCheck = document.getElementById("lvStyleCompactName");

    const sync = () => {
      form.querySelectorAll(".js-lv-style-variant").forEach((b) => {
        const active = b.dataset.val === state.variant;
        b.classList.toggle("forum-btn-primary", active);
        b.classList.toggle("forum-btn-ghost", !active);
      });
      form.querySelectorAll(".js-lv-style-shape").forEach((b) => {
        const active = b.dataset.val === state.shape;
        b.classList.toggle("forum-btn-primary", active);
        b.classList.toggle("forum-btn-ghost", !active);
      });
      form.querySelectorAll(".js-lv-style-icon").forEach((b) => {
        const active = b.dataset.val === state.icon;
        b.classList.toggle("forum-btn-primary", active);
        b.classList.toggle("forum-btn-ghost", !active);
      });
      document.querySelectorAll("#lvStylePreviewBar .forum-lv-badge").forEach((el) => {
        const tone = Array.from(el.classList).find((c) => c.startsWith("lv-") && !c.startsWith("lv-var-") && !c.startsWith("lv-shape-")) || "lv-slate";
        const cls = ["forum-lv-badge", tone];
        if (state.variant !== "soft") cls.push("lv-var-" + state.variant);
        if (state.shape !== "rounded") cls.push("lv-shape-" + state.shape);
        el.className = cls.join(" ");
        const iconHtml = state.icon && state.icon !== "none" ? `<i class="bi ${escHTML(state.icon)} me-1"></i>` : "";
        const txt = state.compact_name ? `LV${el.dataset.lv} ${el.dataset.name}` : `LV${el.dataset.lv}`;
        el.innerHTML = `${iconHtml}${escHTML(txt)}`;
      });
    };

    form.querySelectorAll(".js-lv-style-variant").forEach((b) => b.addEventListener("click", () => { state.variant = b.dataset.val; sync(); }));
    form.querySelectorAll(".js-lv-style-shape").forEach((b) => b.addEventListener("click", () => { state.shape = b.dataset.val; sync(); }));
    form.querySelectorAll(".js-lv-style-icon").forEach((b) => b.addEventListener("click", () => { state.icon = b.dataset.val; sync(); }));
    compactCheck?.addEventListener("change", () => { state.compact_name = compactCheck.checked; sync(); });
    sync();

    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      try {
        await apiFetch("/api/v1/admin/levels/style", "POST", state);
        flashTip("等级徽章全局样式已更新", "success");
        window.location.reload();
      } catch {}
    });
  })();

  // Admin global achievement badge style configurator
  (() => {
    const form = document.getElementById("adminAchStyleForm");
    if (!form) return;
    const state = {
      variant: form.dataset.variant || "soft",
      shape: form.dataset.shape || "pill",
      show_icon: form.dataset.showIcon !== "0",
      shimmer: form.dataset.shimmer === "1",
    };
    const showIconCheck = document.getElementById("achStyleShowIcon");
    const shimmerCheck = document.getElementById("achStyleShimmer");

    const sync = () => {
      form.querySelectorAll(".js-ach-style-variant").forEach((b) => {
        const active = b.dataset.val === state.variant;
        b.classList.toggle("forum-btn-primary", active);
        b.classList.toggle("forum-btn-ghost", !active);
      });
      form.querySelectorAll(".js-ach-style-shape").forEach((b) => {
        const active = b.dataset.val === state.shape;
        b.classList.toggle("forum-btn-primary", active);
        b.classList.toggle("forum-btn-ghost", !active);
      });
      document.querySelectorAll("#achStylePreviewBar .forum-medal-pill").forEach((el) => {
        const tone = el.dataset.tone || "medal-gold";
        const cls = ["forum-medal-pill", tone];
        if (state.variant !== "soft") cls.push("medal-var-" + state.variant);
        if (state.shape !== "pill") cls.push("medal-shape-" + state.shape);
        if (state.shimmer && tone === "medal-gold") cls.push("medal-shimmer");
        el.className = cls.join(" ");
        const iconSlot = el.querySelector(".forum-medal-pill-icon");
        if (iconSlot) iconSlot.classList.toggle("d-none", !state.show_icon);
      });
    };

    form.querySelectorAll(".js-ach-style-variant").forEach((b) => b.addEventListener("click", () => { state.variant = b.dataset.val; sync(); }));
    form.querySelectorAll(".js-ach-style-shape").forEach((b) => b.addEventListener("click", () => { state.shape = b.dataset.val; sync(); }));
    showIconCheck?.addEventListener("change", () => { state.show_icon = showIconCheck.checked; sync(); });
    shimmerCheck?.addEventListener("change", () => { state.shimmer = shimmerCheck.checked; sync(); });
    sync();

    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      try {
        await apiFetch("/api/v1/admin/achievements/style", "POST", state);
        flashTip("成就徽章全局样式已更新", "success");
        window.location.reload();
      } catch {}
    });
  })();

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

    const recycleBtn = e.target.closest(".js-recycle-action");
    if (recycleBtn) {
      const action = recycleBtn.dataset.action;
      const isPurge = action === "purge";
      const ok = await showConfirmModal({
        title: isPurge ? "确认彻底删除" : "确认恢复内容",
        message: isPurge
          ? `确定要永久彻底删除「${recycleBtn.dataset.label}」吗？此操作不可恢复！`
          : `确定要恢复「${recycleBtn.dataset.label}」至前台可见状态吗？`,
        confirmText: isPurge ? "彻底删除" : "确认恢复",
        danger: isPurge,
      });
      if (!ok) return;
      try {
        await apiFetch("/api/v1/admin/recycle", "POST", {
          target_type: recycleBtn.dataset.type,
          id: Number(recycleBtn.dataset.id),
          action,
        });
        flashTip(isPurge ? "已彻底删除" : "内容已恢复至前台", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const saveLinkBtn = e.target.closest(".js-save-link");
    if (saveLinkBtn) {
      const row = saveLinkBtn.closest(".js-link-row");
      try {
        await apiFetch("/api/v1/admin/links", "POST", {
          id: Number(row.dataset.id),
          name: row.querySelector(".js-l-name").value.trim(),
          url: row.querySelector(".js-l-url").value.trim(),
          description: row.querySelector(".js-l-desc").value.trim(),
          sort_order: Number(row.querySelector(".js-l-sort").value || 100),
          is_active: row.querySelector(".js-l-active").checked,
        });
        flashTip("友情链接已更新", "success");
        window.location.reload();
      } catch {}
      return;
    }

    const delLinkBtn = e.target.closest(".js-delete-link");
    if (delLinkBtn) {
      const ok = await showConfirmModal({
        title: "确认删除友情链接",
        message: `确定要删除友情链接「${delLinkBtn.dataset.name}」吗？`,
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch(`/api/v1/admin/links/${delLinkBtn.dataset.id}`, "DELETE");
        flashTip("友情链接已删除", "success");
        window.location.reload();
      } catch {}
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

  document.getElementById("adminCreateLinkForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    try {
      await apiFetch("/api/v1/admin/links", "POST", {
        name: String(fd.get("name") || "").trim(),
        url: String(fd.get("url") || "").trim(),
        description: String(fd.get("description") || "").trim(),
        sort_order: 100,
        is_active: true,
      });
      flashTip("友情链接已新增", "success");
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
    if (file.size > 2 * 1024 * 1024) {
      showToast("头像图片不能超过 2MB", "warning");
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
      if (file.size > 5 * 1024 * 1024) {
        showToast("封面图片不能超过 5MB", "warning");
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
