(() => {
  "use strict";

  // 请求防伪令牌（从页面 meta 标签读取，随写接口请求头提交）
  const csrfToken = document.querySelector('meta[name="csrf-token"]')?.content || "";
  // 跨页跳转后的轻提示缓存键名（写入 sessionStorage，跳转后读取一次即清除）
  const FLASH_KEY = "kubbs_client_flash_tip";
  // HTML 特殊字符转义函数，防止拼接内容时触发 XSS
  const escHTML = (s) => String(s || "").replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
  // 记录各编辑器文本框当前正在进行的图片上传任务，避免未传完就提交表单
  const editorUploads = new WeakMap();

  function editorDraftKey(form) {
    const { draftUserId, threadId } = form.dataset;
    if (!draftUserId) return "";
    return threadId ? `kubbs_draft_reply_${draftUserId}_${threadId}` : `kubbs_draft_new_post_${draftUserId}`;
  }

  function clearEditorDraft(form) {
    const key = editorDraftKey(form);
    if (!key) return;
    try { localStorage.removeItem(key); } catch {}
  }

  function hasPendingEditorUpload(textarea) {
    if (!editorUploads.has(textarea)) return false;
    showToast("图片正在上传，请上传完成后再提交", "warning");
    return true;
  }

  function draftContent(textarea) {
    return (textarea?.value || "").replace(/!\[正在上传图片 [a-z0-9]{0,5}\.\.\.\]\(\)/g, "");
  }

  // 全局轻提示不同状态对应的图标类名映射
  const TIP_ICONS = {
    success: "bi-check-circle-fill",
    error: "bi-x-circle-fill",
    warning: "bi-exclamation-triangle-fill",
    info: "bi-info-circle-fill",
  };

  let toastHideTimer = null;

  function showToast(message, type = "info") {
    const el = document.getElementById("forumTipToast");
    if (!el || !message) return;
    const safeType = TIP_ICONS[type] ? type : "info";
    el.classList.remove("tip-success", "tip-error", "tip-warning", "tip-info");
    el.classList.add(`tip-${safeType}`);
    el.setAttribute("role", safeType === "error" ? "alert" : "status");
    el.setAttribute("aria-live", safeType === "error" ? "assertive" : "polite");

    const icon = document.getElementById("forumTipIcon");
    if (icon) icon.className = `bi ${TIP_ICONS[safeType]} fs-6 flex-shrink-0`;
    document.getElementById("forumTipBody").textContent = message;
    const instance = bootstrap.Toast.getOrCreateInstance(el, { autohide: false });
    instance.show();
    clearTimeout(toastHideTimer);
    toastHideTimer = setTimeout(() => instance.hide(), 2800);
  }

  async function withPending(btn, fn, loadingText = "") {
    let origHTML = "";
    if (btn) {
      if (btn.disabled || btn.dataset.pending === "1") return;
      btn.dataset.pending = "1";
      btn.disabled = true;
      if (loadingText) {
        origHTML = btn.innerHTML;
        btn.textContent = loadingText;
      }
    }
    try {
      return await fn();
    } finally {
      if (btn && btn.dataset.keepDisabled !== "1") {
        if (loadingText && origHTML) btn.innerHTML = origHTML;
        delete btn.dataset.pending;
        btn.disabled = false;
      }
    }
  }

  function syncUnreadBadges(count) {
    const num = Number(count || 0);
    document.querySelectorAll(".forum-unread-dot").forEach((dot) => {
      if (num > 0) {
        dot.textContent = num > 99 ? "99+" : String(num);
      } else {
        dot.remove();
      }
    });
  }

  function flashTip(message, type = "success") {
    sessionStorage.setItem(FLASH_KEY, JSON.stringify({ message, type }));
  }

  window.ForumTip = { show: showToast, flash: flashTip };

  // 页面加载后自动展示服务端或跨页跳转暂存的轻提示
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
    let resp;
    try {
      resp = await fetch(url, opts);
    } catch (netErr) {
      if (netErr?.name !== "AbortError") {
        showToast("网络异常，请检查连接后重试", "error");
      }
      throw netErr;
    }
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

  // 浅色/深色主题切换（同步写入服务端 Cookie，避免服务端渲染闪烁）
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
        document.documentElement.setAttribute("data-bs-theme", current);
      }
    });
  });

  // 退出登录
  document.getElementById("shellLogoutBtn")?.addEventListener("click", (e) => {
    const btn = e.currentTarget;
    withPending(btn, async () => {
      try {
        await apiFetch("/api/v1/auth/logout", "POST");
        btn.dataset.keepDisabled = "1";
        flashTip("已安全退出登录", "info");
        window.location.reload();
      } catch {}
    });
  });

  // 当前会话内关闭广告位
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

  // 每日签到（含连签天数与满 7 天额外奖励）
  document.getElementById("btnCheckin")?.addEventListener("click", (e) => {
    const btn = e.currentTarget;
    withPending(btn, async () => {
      try {
        const data = await apiFetch("/api/v1/checkin", "POST");
        btn.dataset.keepDisabled = "1";
        btn.disabled = true;
        btn.innerHTML = `<i class="bi bi-check2-circle text-success me-1"></i> 今日已签到`;
        const hint = document.getElementById("checkinHint");
        if (hint) {
          const streakPart = data.streak ? ` · 连签 <strong class="forum-num">${data.streak}</strong> 天` : "";
          hint.innerHTML = `今日 <strong class="forum-num">${data.checkin_count}</strong> 人已签${streakPart}`;
        }
        const dots = document.querySelectorAll("#checkinStreakDots .forum-streak-dot");
        if (dots.length && data.streak > 0) {
          const activeCount = ((Number(data.streak) - 1) % dots.length) + 1;
          dots.forEach((dot, idx) => dot.classList.toggle("is-on", idx < activeCount));
        }
        if (data.bonus > 0) {
          showToast(`连续签到 ${data.streak} 天！额外奖励 ${data.bonus} 酷币，当前余额 ${data.balance} 酷币`, "success");
        } else {
          showToast(`签到成功！已连签 ${data.streak || 1} 天，当前余额 ${data.balance} 酷币`, "success");
        }
      } catch {}
    });
  });

  // 版块关注 / 取消关注
  document.addEventListener("click", (e) => {
    const followBtn = e.target.closest(".js-follow-board");
    if (followBtn) {
      const slug = followBtn.dataset.slug;
      withPending(followBtn, async () => {
        try {
          const data = await apiFetch(`/api/v1/boards/${encodeURIComponent(slug)}/follow`, "POST");
          followBtn.classList.toggle("forum-btn-primary", Boolean(data.followed));
          followBtn.classList.toggle("forum-btn-ghost", !data.followed);
          followBtn.classList.remove("border-primary", "text-primary");
          followBtn.innerHTML = data.followed ? '<i class="bi bi-check2 me-1"></i>已关注' : '<i class="bi bi-plus me-1"></i>关注版块';
          showToast(data.followed ? "已关注该版块" : "已取消关注");
        } catch {}
      });
    }
  });

  // 主题详情页互动：点赞、收藏、分享链接、打赏
  document.getElementById("btnLikeThread")?.addEventListener("click", (e) => {
    const btn = e.currentTarget;
    const id = btn.dataset.threadId;
    withPending(btn, async () => {
      try {
        const data = await apiFetch(`/api/v1/threads/${id}/like`, "POST");
        btn.classList.toggle("is-active", Boolean(data.liked));
        btn.setAttribute("aria-pressed", String(Boolean(data.liked)));
        const icon = btn.querySelector(".bi");
        if (icon) {
          icon.classList.toggle("bi-hand-thumbs-up-fill", Boolean(data.liked));
          icon.classList.toggle("bi-hand-thumbs-up", !data.liked);
        }
        const cntEl = document.getElementById("threadLikeCount");
        if (cntEl) cntEl.textContent = data.count;
        showToast(data.liked ? "已赞同该主题" : "已取消赞同");
      } catch {}
    });
  });

  document.getElementById("btnBookmarkThread")?.addEventListener("click", (e) => {
    const btn = e.currentTarget;
    const id = btn.dataset.threadId;
    withPending(btn, async () => {
      try {
        const data = await apiFetch(`/api/v1/threads/${id}/bookmark`, "POST");
        btn.classList.toggle("is-active", Boolean(data.bookmarked));
        btn.setAttribute("aria-pressed", String(Boolean(data.bookmarked)));
        const icon = btn.querySelector(".bi");
        if (icon) {
          icon.classList.toggle("bi-bookmark-fill", Boolean(data.bookmarked));
          icon.classList.toggle("bi-bookmark", !data.bookmarked);
        }
        const label = btn.querySelector("[data-bookmark-label]");
        if (label) {
          label.textContent = data.bookmarked ? "已收藏" : "收藏";
        } else {
          btn.innerHTML = data.bookmarked ? '<i class="bi bi-bookmark-fill me-1"></i>已收藏' : '<i class="bi bi-bookmark me-1"></i>收藏';
        }
        showToast(data.bookmarked ? "已加入收藏" : "已取消收藏");
      } catch {}
    });
  });

  // 收藏夹页原地取消收藏
  document.addEventListener("click", (e) => {
    const btn = e.target.closest(".js-remove-bookmark");
    if (!btn) return;
    const id = btn.dataset.threadId;
    withPending(btn, async () => {
      try {
        const data = await apiFetch(`/api/v1/threads/${id}/bookmark`, "POST");
        if (!data.bookmarked) {
          btn.closest(".js-bookmark-row")?.remove();
          const cntEl = document.getElementById("bookmarksTotalCount");
          if (cntEl) {
            const next = Math.max(0, Number(cntEl.textContent || 0) - 1);
            cntEl.textContent = String(next);
            if (next === 0) {
              document.getElementById("bookmarksEmptyState")?.classList.remove("d-none");
            }
          }
          showToast("已取消收藏");
        }
      } catch {}
    });
  });

  async function copyLink(url, successMessage) {
    try {
      await navigator.clipboard.writeText(url);
      showToast(successMessage, "success");
    } catch {
      showToast("复制失败，请检查剪贴板权限后重试", "error");
    }
  }

  document.getElementById("btnShareThread")?.addEventListener("click", () => {
    copyLink(window.location.href, "帖子链接已复制");
  });

  const threadTipOptions = Array.from(document.querySelectorAll(".js-tip-thread"));
  threadTipOptions.forEach((btn) => {
    btn.addEventListener("click", async () => {
      if (btn.disabled) return;
      const id = btn.dataset.threadId;
      const amount = Number(btn.dataset.amount);
      const toggleBtn = document.getElementById("btnTipThreadToggle");
      if (toggleBtn) bootstrap.Dropdown.getInstance(toggleBtn)?.hide();
      const ok = await showConfirmModal({
        title: "确认打赏楼主",
        message: `确认打赏楼主 ${amount} 酷币吗？酷币将直接转入作者账户。`,
        confirmText: `确认打赏 ${amount} 酷币`,
        danger: false,
      });
      if (!ok) return;
      const options = threadTipOptions.filter((option) => option.dataset.threadId === id && !option.disabled);
      options.forEach((option) => { option.disabled = true; });
      try {
        const data = await apiFetch(`/api/v1/threads/${id}/tip`, "POST", { amount });
        const cntEl = document.getElementById("threadTipCount");
        if (cntEl) cntEl.textContent = data.tips_total;
        if (toggleBtn) {
          toggleBtn.classList.toggle("is-tipped", data.tips_total > 0);
        }
        showToast(`已打赏楼主 +${amount} 酷币，剩余 ${data.balance} 酷币`, "success");
      } catch {
        // 错误提示已在 apiFetch 中统一处理
      } finally {
        options.forEach((option) => { option.disabled = false; });
      }
    });
  });

  // 解锁酷币隐藏内容块与快捷跳转回复框
  document.addEventListener("click", async (e) => {
    const unlockBtn = e.target.closest(".js-unlock-thread");
    if (unlockBtn) {
      const threadId = unlockBtn.dataset.threadId;
      const coins = Number(unlockBtn.dataset.coins);
      const ok = await showConfirmModal({
        title: "解锁隐藏内容",
        message: `确认支付 ${coins} 酷币解锁本帖隐藏内容吗？支付的酷币将全额转入作者账户。`,
        confirmText: `支付 ${coins} 酷币解锁`,
        danger: false,
      });
      if (!ok) return;
      unlockBtn.disabled = true;
      try {
        const data = await apiFetch(`/api/v1/threads/${threadId}/unlock`, "POST", { price: coins });
        flashTip(`解锁成功！已扣除 ${data.spent} 酷币，剩余 ${data.balance} 酷币`, "success");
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
      if (frontModBtn.disabled || frontModBtn.dataset.pending === "1") return;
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
      await withPending(frontModBtn, async () => {
        try {
          const data = await apiFetch(`/api/v1/threads/${id}/moderate`, "POST", {
            action,
            target_board_slug: targetSlug,
          });
          frontModBtn.dataset.keepDisabled = "1";
          if (action === "delete") {
            flashTip("主题已移除并归入回收站", "success");
            window.location.href = data?.board_slug ? `/b/${data.board_slug}` : "/";
          } else {
            flashTip("版务操作已生效", "success");
            window.location.reload();
          }
        } catch {}
      });
      return;
    }

    const frontModReplyBtn = e.target.closest(".js-front-mod-reply");
    if (frontModReplyBtn) {
      if (frontModReplyBtn.disabled || frontModReplyBtn.dataset.pending === "1") return;
      const replyId = frontModReplyBtn.dataset.replyId;
      const floor = frontModReplyBtn.dataset.floor || "";
      const ok = await showConfirmModal({
        title: "确认移除违规楼层",
        message: `确定要移除 #${floor}楼 的回复内容吗？操作将通知发言者并记入审计日志。`,
        confirmText: "确认移除",
        danger: true,
      });
      if (!ok) return;
      await withPending(frontModReplyBtn, async () => {
        try {
          await apiFetch(`/api/v1/replies/${replyId}/moderate`, "POST");
          frontModReplyBtn.dataset.keepDisabled = "1";
          flashTip(`已移除 #${floor}楼 回复`, "success");
          window.location.reload();
        } catch {}
      });
    }
  });

  // 回复楼层互动：点赞、打赏、引用回复、复制楼层链接
  let activeQuoteReplyId = null;
  document.addEventListener("click", async (e) => {
    const likeReply = e.target.closest(".js-like-reply");
    if (likeReply && !likeReply.disabled) {
      const id = likeReply.dataset.replyId;
      likeReply.disabled = true;
      try {
        const data = await apiFetch(`/api/v1/replies/${id}/like`, "POST");
        likeReply.classList.toggle("is-liked", Boolean(data.liked));
        likeReply.setAttribute("aria-pressed", String(data.liked));
        likeReply.setAttribute("aria-label", `点赞，${data.count} 个赞`);
        const icon = likeReply.querySelector(".bi");
        if (icon) {
          icon.classList.toggle("bi-hand-thumbs-up-fill", Boolean(data.liked));
          icon.classList.toggle("bi-hand-thumbs-up", !data.liked);
        }
        const label = likeReply.querySelector("[data-reply-like-label]");
        if (label) {
          label.textContent = data.count > 0 ? String(data.count) : "赞";
        }
      } catch {
        // 错误提示已在 apiFetch 中统一处理
      } finally {
        likeReply.disabled = false;
      }
      return;
    }

    const tipReply = e.target.closest(".js-tip-reply");
    if (tipReply && !tipReply.disabled) {
      const id = tipReply.dataset.replyId;
      const amount = Number(tipReply.dataset.amount || 5);
      const dropdown = tipReply.closest(".dropdown");
      const toggleBtn = dropdown?.querySelector("[data-reply-tip-btn]");
      if (toggleBtn) bootstrap.Dropdown.getInstance(toggleBtn)?.hide();
      const ok = await showConfirmModal({
        title: "确认打赏该楼层",
        message: `确认打赏该楼层作者 ${amount} 酷币吗？酷币将直接转入对方账户。`,
        confirmText: `确认打赏 ${amount} 酷币`,
        danger: false,
      });
      if (!ok) return;
      tipReply.disabled = true;
      toggleBtn?.focus({ preventScroll: true });
      try {
        const data = await apiFetch(`/api/v1/replies/${id}/tip`, "POST", { amount });
        if (toggleBtn) {
          toggleBtn.classList.toggle("has-tips", data.tips_total > 0);
          const label = toggleBtn.querySelector("[data-reply-tip-label]");
          if (label) label.textContent = data.tips_total > 0 ? String(data.tips_total) : "打赏";
        }
        const summary = dropdown?.querySelector("[data-reply-tip-summary]");
        if (summary) {
          const totalEl = summary.querySelector("[data-reply-tip-total]");
          if (totalEl) totalEl.textContent = String(data.tips_total);
          summary.hidden = data.tips_total === 0;
        }
        showToast(`已打赏该楼层 +${amount} 酷币，剩余 ${data.balance} 酷币`, "success");
      } catch {
        // 错误提示已在 apiFetch 中统一处理
      } finally {
        tipReply.disabled = false;
      }
      return;
    }

    const quoteBtn = e.target.closest(".js-quote-reply");
    if (quoteBtn) {
      activeQuoteReplyId = Number(quoteBtn.dataset.replyId);
      const box = document.getElementById("replyQuotePreview");
      if (box) {
        box.classList.remove("d-none");
        const excerpt = (quoteBtn.dataset.excerpt || "").trim();
        const suffix = excerpt ? `：${excerpt}` : "";
        document.getElementById("replyQuoteText").textContent = `正在回复 ${quoteBtn.dataset.author} · #${quoteBtn.dataset.floor}楼${suffix}`;
      }
      document.getElementById("replyBox")?.scrollIntoView({ behavior: "smooth", block: "nearest" });
      setTimeout(() => document.getElementById("replyTextarea")?.focus(), 180);
      return;
    }

    const copyFloorBtn = e.target.closest(".js-copy-floor-link");
    if (copyFloorBtn) {
      const floor = copyFloorBtn.dataset.floor;
      const url = new URL(window.location.href);
      url.searchParams.delete("page");
      url.searchParams.set("floor", floor);
      if (url.searchParams.get("sort") === "author" || url.searchParams.get("sort") === "hot") {
        url.searchParams.set("sort", "asc");
      }
      url.hash = `floor-${floor}`;
      await copyLink(url.toString(), `已复制 #${floor}楼 固定链接`);
      return;
    }

    // 同页内引用楼层或最佳答案快捷锚点平滑滚动高亮
    const samePageAnchor = e.target.closest('.forum-reply-quote a[href*="#floor-"], .forum-accepted-anchor[href*="#floor-"]');
    if (samePageAnchor) {
      const hashIdx = samePageAnchor.href.indexOf("#floor-");
      if (hashIdx !== -1) {
        const targetId = samePageAnchor.href.slice(hashIdx + 1);
        const targetEl = document.getElementById(targetId);
        if (targetEl) {
          e.preventDefault();
          history.replaceState?.(null, "", `#${targetId}`);
          targetEl.scrollIntoView({ behavior: "smooth", block: "center" });
          targetEl.classList.remove("is-highlighted");
          void targetEl.offsetWidth;
          targetEl.classList.add("is-highlighted");
          setTimeout(() => targetEl.classList.remove("is-highlighted"), 1800);
        }
      }
    }
  });

  document.getElementById("btnClearQuote")?.addEventListener("click", () => {
    activeQuoteReplyId = null;
    document.getElementById("replyQuotePreview")?.classList.add("d-none");
  });

  // 提交回复表单
  document.getElementById("replyForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    if (form.dataset.submitting === "1") return;
    const submitBtn = form.querySelector('button[type="submit"]');
    const threadId = form.dataset.threadId;
    const ta = document.getElementById("replyTextarea");
    if (hasPendingEditorUpload(ta)) return;
    const content = ta?.value.trim() || "";
    if (!content) {
      ensureEditorWritable(ta);
      showToast("请输入回复内容", "warning");
      ta?.focus();
      return;
    }
    form.dataset.submitting = "1";
    let navigated = false;
    withPending(submitBtn, async () => {
      try {
        const data = await apiFetch(`/api/v1/threads/${threadId}/replies`, "POST", {
          content,
          quote_reply_id: activeQuoteReplyId,
        });
        navigated = true;
        if (submitBtn) submitBtn.dataset.keepDisabled = "1";
        clearEditorDraft(form);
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
      } finally {
        if (!navigated) delete form.dataset.submitting;
      }
    }, "发表中...");
  });

  // 发帖页折叠式附加项（标签 / 酷币悬赏 / 附加投票）
  (() => {
    const syncPostExtraPills = () => {
      const tagsVal = document.getElementById("editorTags")?.value.trim() || "";
      const tagsPanel = document.getElementById("postExtraPanel-tags");
      const tagsBtn = document.querySelector('.js-toggle-post-extra[data-extra="tags"]');
      const tagsLbl = document.getElementById("postExtraTagsLabel");
      if (tagsBtn && tagsPanel) {
        const open = !tagsPanel.classList.contains("d-none");
        tagsBtn.classList.toggle("active", open || !!tagsVal);
        if (tagsLbl) tagsLbl.textContent = tagsVal ? "标签已设置" : "添加标签";
      }

      const bountyVal = Number(document.getElementById("editorBounty")?.value || 0);
      const bountyPanel = document.getElementById("postExtraPanel-bounty");
      const bountyBtn = document.querySelector('.js-toggle-post-extra[data-extra="bounty"]');
      const bountyLbl = document.getElementById("postExtraBountyLabel");
      if (bountyBtn && bountyPanel) {
        const open = !bountyPanel.classList.contains("d-none");
        bountyBtn.classList.toggle("active", open || bountyVal > 0);
        if (bountyLbl) bountyLbl.textContent = bountyVal > 0 ? `悬赏 ${bountyVal} 币` : "酷币悬赏";
      }

      const pollChk = document.getElementById("togglePollBuilder");
      const pollPanel = document.getElementById("postExtraPanel-poll");
      const pollBtn = document.querySelector('.js-toggle-post-extra[data-extra="poll"]');
      const pollLbl = document.getElementById("postExtraPollLabel");
      if (pollBtn && pollPanel && pollChk) {
        pollBtn.classList.toggle("active", pollChk.checked);
        if (pollLbl) pollLbl.textContent = pollChk.checked ? "已开启投票" : "附加投票";
      }
    };

    document.addEventListener("click", (e) => {
      const btn = e.target.closest(".js-toggle-post-extra");
      if (btn) {
        const kind = btn.dataset.extra;
        const panel = document.getElementById(`postExtraPanel-${kind}`);
        if (!panel) return;
        const willShow = panel.classList.contains("d-none");
        panel.classList.toggle("d-none", !willShow);
        if (kind === "poll") {
          const chk = document.getElementById("togglePollBuilder");
          if (chk) chk.checked = willShow;
        }
        syncPostExtraPills();
        if (willShow) {
          panel.querySelector("input:not([type='checkbox']), select")?.focus();
        }
        return;
      }

      if (e.target.closest(".js-close-post-poll")) {
        const chk = document.getElementById("togglePollBuilder");
        const panel = document.getElementById("postExtraPanel-poll");
        if (chk) chk.checked = false;
        panel?.classList.add("d-none");
        syncPostExtraPills();
      }
    });

    document.getElementById("editorTags")?.addEventListener("input", syncPostExtraPills);
    document.getElementById("editorBounty")?.addEventListener("change", syncPostExtraPills);
    window.syncPostExtraPills = syncPostExtraPills;
    syncPostExtraPills();
  })();

  document.getElementById("btnAddPollOption")?.addEventListener("click", () => {
    const list = document.getElementById("pollOptionsList");
    if (!list) return;
    const count = list.querySelectorAll(".js-poll-opt").length;
    if (count >= 6) {
      showToast("最多支持添加 6 个投票选项", "warning");
      return;
    }
    const row = document.createElement("div");
    row.className = "input-group input-group-sm js-poll-opt-row";
    const input = document.createElement("input");
    input.type = "text";
    input.className = "form-control js-poll-opt";
    input.placeholder = `选项 ${count + 1}`;
    input.maxLength = 80;
    const rmBtn = document.createElement("button");
    rmBtn.type = "button";
    rmBtn.className = "btn forum-btn-ghost js-remove-poll-opt";
    rmBtn.setAttribute("aria-label", "移除此选项");
    rmBtn.innerHTML = '<i class="bi bi-x-lg"></i>';
    row.append(input, rmBtn);
    list.appendChild(row);
    input.focus();
  });

  document.addEventListener("click", (e) => {
    const rmBtn = e.target.closest(".js-remove-poll-opt");
    if (!rmBtn) return;
    const list = document.getElementById("pollOptionsList");
    rmBtn.closest(".js-poll-opt-row")?.remove();
    list?.querySelectorAll(".js-poll-opt").forEach((el, idx) => {
      el.placeholder = `选项 ${idx + 1}`;
    });
  });

  // 主题详情页参与投票
  document.getElementById("pollVoteForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    if (form.dataset.submitting === "1") return;
    const submitBtn = form.querySelector('button[type="submit"]');
    const pollId = form.dataset.pollId;
    const checked = Array.from(form.querySelectorAll('input[name="poll_option"]:checked')).map((el) => Number(el.value));
    if (checked.length === 0) {
      showToast("请至少选择一个投票选项", "warning");
      return;
    }
    form.dataset.submitting = "1";
    let navigated = false;
    withPending(submitBtn, async () => {
      try {
        await apiFetch(`/api/v1/polls/${pollId}/vote`, "POST", { option_ids: checked });
        navigated = true;
        if (submitBtn) submitBtn.dataset.keepDisabled = "1";
        flashTip("投票成功！已为你展示实时统计结果", "success");
        window.location.reload();
      } catch {
      } finally {
        if (!navigated) delete form.dataset.submitting;
      }
    }, "提交中...");
  });

  // 发布 / 编辑主题表单提交（含标题计数与编辑态取消防丢确认）
  (() => {
    const form = document.getElementById("postEditorForm");
    if (!form) return;
    const titleEl = document.getElementById("editorTitle");
    const titleCountEl = document.getElementById("editorTitleCount");
    const syncTitleCount = () => {
      if (titleEl && titleCountEl) {
        titleCountEl.textContent = `${titleEl.value.length} / ${titleEl.maxLength || 60}`;
      }
    };
    titleEl?.addEventListener("input", syncTitleCount);
    syncTitleCount();

    let isEditDirty = false;
    if (form.dataset.editId) {
      form.addEventListener("input", () => { isEditDirty = true; });
      form.addEventListener("change", () => { isEditDirty = true; });
      form.querySelector(".js-cancel-edit")?.addEventListener("click", async (ev) => {
        if (!isEditDirty) return;
        ev.preventDefault();
        const href = ev.currentTarget.getAttribute("href");
        const ok = await showConfirmModal({
          title: "放弃未保存的修改？",
          message: "你对主题内容做了修改但尚未保存，确定要离开编辑页吗？",
          confirmText: "放弃并返回",
          danger: true,
        });
        if (ok && href) {
          window.location.href = href;
        }
      });
    }

    form.addEventListener("submit", (e) => {
      e.preventDefault();
      if (form.dataset.submitting === "1") return;
      const submitBtn = form.querySelector('button[type="submit"]');
      const editId = form.dataset.editId;
      const contentEl = document.getElementById("editorContent");
      if (hasPendingEditorUpload(contentEl)) return;
      const payload = {
        board_slug: document.getElementById("editorBoard").value,
        title: titleEl?.value.trim() || "",
        tags: document.getElementById("editorTags")?.value.trim() || "",
        content: contentEl?.value.trim() || "",
        bounty_coins: Number(document.getElementById("editorBounty")?.value || 0),
      };
      if (!payload.title) {
        showToast("请输入主题标题", "warning");
        titleEl?.focus();
        return;
      }
      if (!payload.content) {
        ensureEditorWritable(contentEl);
        showToast("请输入正文内容", "warning");
        contentEl?.focus();
        return;
      }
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
      form.dataset.submitting = "1";
      let navigated = false;
      withPending(submitBtn, async () => {
        try {
          const data = editId
            ? await apiFetch(`/api/v1/threads/${editId}`, "PUT", payload)
            : await apiFetch("/api/v1/threads", "POST", payload);
          navigated = true;
          if (submitBtn) submitBtn.dataset.keepDisabled = "1";
          isEditDirty = false;
          if (!editId) clearEditorDraft(form);
          flashTip(editId ? "主题修改已保存" : "主题发布成功！", "success");
          window.location.href = `/t/${data.id}`;
        } catch {
        } finally {
          if (!navigated) delete form.dataset.submitting;
        }
      }, editId ? "保存中..." : "发布中...");
    });
  })();

  // 账号设置页：头像选择、资料保存与实时名片同步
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
    // 账号设置页当前激活分栏的本地存储键名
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

    // 账号设置内：成就列表筛选（全部 / 已解锁 / 未达成）
    document.querySelectorAll("#settingsAchFilterGroup .js-settings-ach-filter").forEach((btn) => {
      btn.addEventListener("click", () => {
        const filter = btn.dataset.filter || "all";
        document.querySelectorAll("#settingsAchFilterGroup .js-settings-ach-filter").forEach((b) => b.classList.toggle("active", b === btn));
        let visibleCount = 0;
        document.querySelectorAll("#settingsAchGrid .js-settings-ach-col").forEach((col) => {
          const hide = filter !== "all" && col.dataset.state !== filter;
          col.classList.toggle("d-none", hide);
          if (!hide) visibleCount += 1;
        });
        document.getElementById("settingsAchEmpty")?.classList.toggle("d-none", visibleCount > 0);
      });
    });
  })();

  const savedProfileState = {
    avatar: document.getElementById("setAvatar")?.value || "",
    bio: document.getElementById("setBio")?.value || "",
    signature: document.getElementById("setSig")?.value || "",
  };

  document.getElementById("profileSettingsForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const submitBtn = e.currentTarget.querySelector('button[type="submit"]');
    const bio = document.getElementById("setBio")?.value || "";
    const signature = document.getElementById("setSig")?.value || "";
    withPending(submitBtn, async () => {
      try {
        await apiFetch("/api/v1/profile", "PUT", {
          avatar: savedProfileState.avatar,
          bio,
          signature,
        });
        savedProfileState.bio = bio;
        savedProfileState.signature = signature;
        showToast("个人资料已保存", "success");
      } catch {}
    });
  });

  document.getElementById("btnSavePresetAvatar")?.addEventListener("click", (e) => {
    const btn = e.currentTarget;
    const avatar = document.getElementById("setAvatar")?.value || "";
    withPending(btn, async () => {
      try {
        await apiFetch("/api/v1/profile", "PUT", {
          avatar,
          bio: savedProfileState.bio,
          signature: savedProfileState.signature,
        });
        savedProfileState.avatar = avatar;
        document.querySelectorAll(".js-current-user-avatar").forEach((img) => {
          if (avatar) img.src = avatar;
        });
        showToast("内置头像已应用生效", "success");
      } catch {}
    });
  });

  // 发帖与回复编辑器图片上传（支持点击工具栏、剪贴板粘贴与拖拽上传）
  // 编辑器允许上传的图片 MIME 类型白名单
  const ALLOWED_EDITOR_IMAGE_TYPES = new Set(["image/jpeg", "image/png", "image/gif", "image/webp"]);
  const sharedFileInput = document.createElement("input");
  sharedFileInput.type = "file";
  sharedFileInput.accept = "image/jpeg,image/png,image/gif,image/webp";
  sharedFileInput.multiple = true;
  sharedFileInput.className = "d-none";
  document.body.appendChild(sharedFileInput);

  async function uploadEditorImages(files, textarea) {
    if (!files.length || !textarea) return;
    editorUploads.set(textarea, (editorUploads.get(textarea) || 0) + 1);
    try {
      for (const file of files) {
        await uploadEditorImageFile(file, textarea);
      }
    } finally {
      const remaining = editorUploads.get(textarea) - 1;
      if (remaining) editorUploads.set(textarea, remaining);
      else editorUploads.delete(textarea);
    }
  }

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
    const ta = activeUploadTargetId ? document.getElementById(activeUploadTargetId) : null;
    ensureEditorWritable(ta);
    sharedFileInput.value = "";
    sharedFileInput.click();
  });

  sharedFileInput.addEventListener("change", async () => {
    const files = Array.from(sharedFileInput.files || []);
    const textarea = activeUploadTargetId ? document.getElementById(activeUploadTargetId) : null;
    await uploadEditorImages(files, textarea);
  });

  document.addEventListener("paste", async (e) => {
    const textarea = e.target?.closest?.(".js-md-editor");
    if (!textarea || !e.clipboardData) return;
    const imgFiles = [];
    for (const item of e.clipboardData.items || []) {
      if (item.kind === "file" && item.type.startsWith("image/")) {
        const f = item.getAsFile();
        if (f) imgFiles.push(f);
      }
    }
    if (imgFiles.length) {
      e.preventDefault();
      await uploadEditorImages(imgFiles, textarea);
      return;
    }

    // 智能粘贴链接：选中文字时直接粘贴 URL 自动包裹为 [文字](URL)
    const start = textarea.selectionStart ?? 0;
    const end = textarea.selectionEnd ?? 0;
    if (start !== end) {
      const selected = textarea.value.slice(start, end);
      const clipText = (e.clipboardData.getData("text/plain") || "").trim();
      if (
        /^https?:\/\/[^\s<>()]+$/i.test(clipText) &&
        !selected.includes("\n") &&
        !/^https?:\/\//i.test(selected.trim())
      ) {
        e.preventDefault();
        const mdLink = `[${selected}](${clipText})`;
        textarea.setRangeText(mdLink, start, end, "end");
        textarea.dispatchEvent(new Event("input", { bubbles: true }));
      }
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
    await uploadEditorImages(files, textarea);
  });

  // 消息通知与站内私信交互
  document.getElementById("btnMarkAllRead")?.addEventListener("click", (e) => {
    const btn = e.currentTarget;
    withPending(btn, async () => {
      try {
        const data = await apiFetch("/api/v1/notifications/read-all", "POST");
        document.querySelectorAll(".forum-notify-item.unread").forEach((item) => item.classList.remove("unread"));
        document.querySelectorAll(".js-unread-badge, .js-mark-one-read").forEach((el) => el.remove());
        syncUnreadBadges(data.unread_count);
        showToast("所有通知已标记已读", "success");
      } catch {}
    });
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
      syncUnreadBadges(data?.unread_count ?? 0);
      showToast("已标记为已读", "success");
    } catch {
      btn.disabled = false;
    }
  });

  (() => {
    const dmList = document.getElementById("dmMessageList");
    if (dmList) {
      dmList.scrollTop = dmList.scrollHeight;
      if (window.innerWidth < 768 && dmList.dataset.hasPeer === "1") {
        dmList.closest(".forum-dm-main")?.scrollIntoView({ behavior: "auto", block: "start" });
      }
    }
  })();

  document.getElementById("dmForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    if (form.dataset.submitting === "1") return;
    const submitBtn = form.querySelector('button[type="submit"]');
    const input = document.getElementById("dmInput");
    const content = input?.value.trim() || "";
    if (!content) return;
    form.dataset.submitting = "1";
    withPending(submitBtn, async () => {
      try {
        await apiFetch("/api/v1/messages", "POST", {
          peer: form.dataset.peer,
          content,
        });
        const dmList = document.getElementById("dmMessageList");
        if (dmList) {
          dmList.querySelector(".js-dm-empty")?.remove();
          const row = document.createElement("div");
          row.className = "d-flex flex-column align-items-end";
          const selfName = dmList.dataset.selfName || "我";
          row.innerHTML = `<div class="forum-chat-bubble mine">${escHTML(content)}</div><span class="text-muted mt-1" style="font-size:11px;">${escHTML(selfName)} · 刚刚</span>`;
          dmList.appendChild(row);
          dmList.scrollTop = dmList.scrollHeight;
        }
        input.value = "";
        input.focus();
      } catch {
      } finally {
        delete form.dataset.submitting;
      }
    });
  });

  // 登录 / 注册页表单提交与图形验证码刷新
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
      } else {
        showToast("验证码加载失败，请点击图片重试", "error");
      }
    } catch {
      showToast("验证码加载失败，请检查网络后重试", "error");
    }
  }

  document.addEventListener("click", (e) => {
    const toggle = e.target.closest(".js-toggle-pwd");
    if (!toggle) return;
    const targetId = toggle.dataset.target;
    const input = targetId ? document.getElementById(targetId) : toggle.closest(".input-group")?.querySelector("input");
    if (!input) return;
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    const icon = toggle.querySelector(".bi");
    if (icon) {
      icon.classList.toggle("bi-eye", !show);
      icon.classList.toggle("bi-eye-slash", show);
    }
    toggle.setAttribute("aria-label", show ? "隐藏密码" : "显示密码");
  });

  const initLoginCaptchaBlock = document.getElementById("loginCaptchaBlock");
  if (initLoginCaptchaBlock && !initLoginCaptchaBlock.classList.contains("d-none")) {
    refreshCaptcha("login", true);
  }

  document.querySelectorAll(".js-refresh-captcha").forEach((img) => {
    img.addEventListener("click", () => refreshCaptcha(img.dataset.prefix, true));
  });

  (() => {
    const authTabs = document.querySelectorAll("#authTabs .nav-link");
    if (!authTabs.length) return;
    const switchAuthMode = (mode, syncUrl = true, focusInput = false) => {
      const isLogin = mode !== "register";
      authTabs.forEach((b) => b.classList.toggle("active", (b.dataset.mode === "login") === isLogin));
      document.getElementById("pageLoginForm")?.classList.toggle("d-none", !isLogin);
      document.getElementById("pageRegisterForm")?.classList.toggle("d-none", isLogin);
      if (syncUrl && history.replaceState) {
        const u = new URL(window.location.href);
        if (isLogin) u.searchParams.delete("mode");
        else u.searchParams.set("mode", "register");
        history.replaceState(null, "", u.pathname + u.search);
      }
      if (isLogin) {
        const blk = document.getElementById("loginCaptchaBlock");
        if (blk && !blk.classList.contains("d-none")) {
          refreshCaptcha("login", true);
        }
        if (focusInput) document.getElementById("loginAccount")?.focus();
      } else {
        refreshCaptcha("reg", true);
        if (focusInput) document.getElementById("regName")?.focus();
      }
    };

    authTabs.forEach((btn) => {
      btn.addEventListener("click", () => switchAuthMode(btn.dataset.mode, true, true));
    });

    const params = new URLSearchParams(window.location.search);
    if (params.get("mode") === "register" || window.location.hash === "#register") {
      switchAuthMode("register", false, false);
    }
  })();

  function sanitizeLocalRedirect(raw) {
    const val = String(raw || "/").trim();
    if (!val.startsWith("/") || val.startsWith("//") || val.includes("\\")) {
      return "/";
    }
    return val;
  }

  document.getElementById("pageLoginForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const submitBtn = form.querySelector('button[type="submit"]');
    const redirect = sanitizeLocalRedirect(form.dataset.redirect);
    const blk = document.getElementById("loginCaptchaBlock");
    withPending(submitBtn, async () => {
      try {
        const data = await apiFetch("/api/v1/auth/login", "POST", {
          account: document.getElementById("loginAccount").value.trim(),
          password: document.getElementById("loginPassword").value,
          captcha_id: document.getElementById("loginCaptchaId").value,
          captcha_answer: document.getElementById("loginCaptchaInput").value.trim(),
        });
        if (submitBtn) submitBtn.dataset.keepDisabled = "1";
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
  });

  document.getElementById("pageRegisterForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const submitBtn = form.querySelector('button[type="submit"]');
    const redirect = sanitizeLocalRedirect(form.dataset.redirect);
    const regCoins = Number(form.dataset.regCoins ?? 80);
    withPending(submitBtn, async () => {
      try {
        const data = await apiFetch("/api/v1/auth/register", "POST", {
          username: document.getElementById("regName").value.trim(),
          email: document.getElementById("regEmail").value.trim(),
          password: document.getElementById("regPwd").value,
          captcha_id: document.getElementById("regCaptchaId").value,
          captcha_answer: document.getElementById("regCaptchaInput").value.trim(),
        });
        if (submitBtn) submitBtn.dataset.keepDisabled = "1";
        const coinNote = regCoins > 0 ? `！已赠送 ${regCoins} 酷币` : "！";
        flashTip(`注册成功，欢迎加入社区 ${data.user?.username || ""}${coinNote}`, "success");
        window.location.href = redirect;
      } catch {
        refreshCaptcha("reg", true);
      }
    });
  });

  // 通用二次确认弹窗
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

  function applyMarkdownFormat(ta, action, extraArg) {
    ensureEditorWritable(ta);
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
      case "task":
        prefixLines("- [ ] ", "待办事项");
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
      case "table": {
        const lead = start > 0 && ta.value[start - 1] !== "\n" ? "\n\n" : "";
        const tbl = "| 列 1 | 列 2 | 列 3 |\n| --- | --- | --- |\n| 内容 | 内容 | 内容 |\n";
        ta.setRangeText(lead + tbl, start, end, "end");
        const colStart = start + lead.length + 2;
        ta.setSelectionRange(colStart, colStart + 3);
        break;
      }
      case "hr": {
        const lead = start > 0 && ta.value[start - 1] !== "\n" ? "\n\n" : "\n";
        ta.setRangeText(`${lead}---\n\n`, start, end, "end");
        break;
      }
      case "hide-reply":
      case "hide-coin":
      case "hide-coin-10":
      case "hide-coin-30": {
        let coins = Number(extraArg) || 10;
        if (action === "hide-coin-30") coins = 30;
        coins = Math.max(1, Math.min(1000, Math.round(coins)));
        const marker = action === "hide-reply" ? ":::reply" : `:::coin=${coins}`;
        const placeholder = action === "hide-reply" ? "在此输入回复后可见的隐藏内容..." : "在此输入付费解锁后可见的内容...";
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
        ensureEditorWritable(ta);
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


  // =========================================================================
  // 一体化 Markdown 编辑器引擎（默认简洁模式 ↔ 全功能模式 / 分栏预览 / 全屏 / 键盘手感）
  // =========================================================================
  function autoResizeEditor(ta) {
    if (!ta) return;
    const shell = ta.closest("[data-md-shell]");
    if (shell && (shell.classList.contains("is-fullscreen") || shell.dataset.view === "split" || shell.dataset.view === "preview")) {
      ta.style.height = "";
      return;
    }
    const minRows = Math.max(2, Number(ta.dataset.minRows || 4));
    const scope = shell?.dataset.scope || "reply";
    const minPx = minRows * 24 + 20;
    const maxPx = scope === "post" ? 560 : 380;
    ta.style.height = "auto";
    const nextPx = Math.min(maxPx, Math.max(minPx, ta.scrollHeight + 2));
    ta.style.height = `${nextPx}px`;
  }

  function syncEditorShellMeta(shell) {
    if (!shell) return;
    const ta = document.getElementById(shell.dataset.target);
    const countEl = shell.querySelector(".js-md-char-count");
    if (ta && countEl) {
      const len = Array.from(ta.value.replace(/\s+/g, "")).length;
      countEl.textContent = `${len} 字`;
    }
    const statusEl = shell.querySelector(".forum-md-status");
    const clearBtn = shell.querySelector("#btnClearPostDraft");
    const hasStatus = !!(statusEl?.textContent.trim() || (clearBtn && !clearBtn.classList.contains("d-none")));
    shell.classList.toggle("has-status", hasStatus);
  }

  const mdPreviewTimers = new WeakMap();
  const mdPreviewCache = new WeakMap();

  async function renderShellPreview(shell, force) {
    if (!shell) return;
    const ta = document.getElementById(shell.dataset.target);
    const previewEl = document.getElementById(shell.dataset.preview);
    if (!ta || !previewEl) return;
    const md = ta.value.trim();
    if (!md) {
      mdPreviewCache.set(shell, "");
      previewEl.innerHTML = '<div class="text-muted small py-3">输入内容后将在此实时显示渲染预览...</div>';
      return;
    }
    if (!force && mdPreviewCache.get(shell) === md) return;
    mdPreviewCache.set(shell, md);
    try {
      const data = await apiFetch("/api/v1/markdown/preview", "POST", { content: md });
      if (ta.value.trim() !== md && !force) return;
      previewEl.innerHTML = data.html || '<span class="text-muted small">暂无内容</span>';
      highlightCodeBlocks(previewEl);
    } catch {}
  }

  function scheduleSplitPreview(shell) {
    if (!shell || shell.dataset.view !== "split") return;
    const prev = mdPreviewTimers.get(shell);
    if (prev) clearTimeout(prev);
    mdPreviewTimers.set(
      shell,
      setTimeout(() => renderShellPreview(shell, false), 260)
    );
  }

  async function setEditorView(shell, nextView) {
    if (!shell) return;
    const ta = document.getElementById(shell.dataset.target);
    const previewEl = document.getElementById(shell.dataset.preview);
    if (!ta || !previewEl) return;

    if (nextView === "split" && window.innerWidth < 768) {
      nextView = "preview";
    }
    if (nextView === "preview" && !ta.value.trim()) {
      showToast("请先输入内容再预览", "info");
      return;
    }

    if (nextView === "preview" || nextView === "split") {
      await renderShellPreview(shell, true);
    }

    shell.dataset.view = nextView;
    ta.classList.toggle("d-none", nextView === "preview");
    previewEl.classList.toggle("d-none", nextView === "write");

    shell.querySelectorAll(".js-md-set-view").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.view === nextView);
    });
    const quickBtn = shell.querySelector(".js-md-quick-preview");
    if (quickBtn) {
      const isPrev = nextView === "preview";
      quickBtn.classList.toggle("active", isPrev);
      quickBtn.innerHTML = isPrev
        ? '<i class="bi bi-pencil"></i><span>编辑</span>'
        : '<i class="bi bi-eye"></i><span>预览</span>';
    }

    if (nextView === "write") {
      autoResizeEditor(ta);
    } else {
      ta.style.height = "";
    }
  }

  function setEditorFullscreen(shell, active) {
    if (!shell) return;
    const ta = document.getElementById(shell.dataset.target);
    shell.classList.toggle("is-fullscreen", active);
    document.body.classList.toggle("has-md-fullscreen", active);
    shell.closest(".modal")?.classList.toggle("has-md-fullscreen", active);
    const fsBtn = shell.querySelector(".js-md-fullscreen");
    if (fsBtn) {
      fsBtn.classList.toggle("active", active);
      fsBtn.title = active ? "退出全屏 (Esc)" : "全屏写作 (Esc 退出)";
      fsBtn.innerHTML = active ? '<i class="bi bi-fullscreen-exit"></i>' : '<i class="bi bi-arrows-fullscreen"></i>';
    }
    if (!active && ta) {
      autoResizeEditor(ta);
    }
    ta?.focus();
  }

  function applyEditorMode(shell, mode, persist) {
    if (!shell) return;
    const nextMode = mode === "full" ? "full" : "compact";
    shell.dataset.mode = nextMode;
    const labelEl = shell.querySelector(".js-md-mode-label");
    if (labelEl) {
      labelEl.textContent = nextMode === "full" ? "简洁" : "全功能";
    }
    if (nextMode === "compact") {
      if (shell.classList.contains("is-fullscreen")) {
        setEditorFullscreen(shell, false);
      }
      if (shell.dataset.view === "split") {
        setEditorView(shell, "write");
      }
    }
    syncEditorShellMeta(shell);
    const ta = document.getElementById(shell.dataset.target);
    autoResizeEditor(ta);

    if (persist) {
      const scope = shell.dataset.scope || "reply";
      try {
        localStorage.setItem(`kubbs_md_mode_${scope}`, nextMode);
      } catch {}
    }
  }

  function ensureEditorWritable(ta) {
    if (!ta) return;
    const shell = ta.closest("[data-md-shell]");
    if (shell && shell.dataset.view === "preview") {
      setEditorView(shell, "write");
    }
  }

  // 初始化页面上所有 Markdown 编辑器实例
  document.querySelectorAll("[data-md-shell]").forEach((shell) => {
    const scope = shell.dataset.scope || "reply";
    let savedMode = "compact";
    try {
      if (localStorage.getItem(`kubbs_md_mode_${scope}`) === "full") {
        savedMode = "full";
      }
    } catch {}
    applyEditorMode(shell, savedMode, false);

    const ta = document.getElementById(shell.dataset.target);
    const previewEl = document.getElementById(shell.dataset.preview);
    if (ta) {
      ta.addEventListener("input", () => {
        autoResizeEditor(ta);
        syncEditorShellMeta(shell);
        scheduleSplitPreview(shell);
      });
      // 分栏模式下按比例联动预览滚动位置
      ta.addEventListener("scroll", () => {
        if (shell.dataset.view !== "split" || !previewEl) return;
        const maxTa = ta.scrollHeight - ta.clientHeight;
        const maxPv = previewEl.scrollHeight - previewEl.clientHeight;
        if (maxTa > 0 && maxPv > 0) {
          previewEl.scrollTop = (ta.scrollTop / maxTa) * maxPv;
        }
      });
    }
  });

  document.getElementById("editReplyModal")?.addEventListener("shown.bs.modal", () => {
    const ta = document.getElementById("editReplyContent");
    const shell = ta?.closest("[data-md-shell]");
    if (shell) {
      setEditorView(shell, "write");
      syncEditorShellMeta(shell);
    }
    autoResizeEditor(ta);
    ta?.focus();
  });

  document.getElementById("editReplyModal")?.addEventListener("hidden.bs.modal", () => {
    const shell = document.querySelector("#editReplyModal [data-md-shell]");
    if (shell?.classList.contains("is-fullscreen")) {
      setEditorFullscreen(shell, false);
    }
  });

  function isInsideCodeFence(text, pos) {
    const before = text.slice(0, pos);
    const fences = before.match(/^[ \t]*(?:```|~~~)/gm);
    return !!(fences && fences.length % 2 === 1);
  }

  // 编辑器键盘手感增强：Ctrl/Cmd+Enter 提交、Ctrl/Cmd+B/I/K 格式化、列表智能续行、Tab 缩进、Esc 退出全屏
  document.addEventListener("keydown", (e) => {
    if (e.isComposing) return;

    if (e.key === "Escape") {
      const fsShell = document.querySelector(".forum-md-shell.is-fullscreen");
      const mentionOpen = document.querySelector(".forum-mention-popover:not(.d-none)");
      const emojiOpen = document.querySelector(".forum-emoji-popover");
      if (fsShell && !mentionOpen && !emojiOpen) {
        e.preventDefault();
        setEditorFullscreen(fsShell, false);
        return;
      }
    }

    const ta = e.target?.closest?.(".js-md-editor");
    if (!ta) return;

    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      if (e.key === "Enter") {
        e.preventDefault();
        ta.closest("form")?.requestSubmit();
        return;
      }
      const key = e.key.toLowerCase();
      if (key === "b") {
        e.preventDefault();
        applyMarkdownFormat(ta, "bold");
        return;
      }
      if (key === "i") {
        e.preventDefault();
        applyMarkdownFormat(ta, "italic");
        return;
      }
      if (key === "k") {
        e.preventDefault();
        applyMarkdownFormat(ta, "link");
        return;
      }
    }

    // 若 @mention 联想浮层正在开启，优先让浮层处理 Enter / Tab
    if (document.querySelector(".forum-mention-popover:not(.d-none)")) return;

    // 智能列表与引用续行（Enter）
    if (e.key === "Enter" && !e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const start = ta.selectionStart ?? 0;
      const end = ta.selectionEnd ?? 0;
      if (start === end && !isInsideCodeFence(ta.value, start)) {
        const val = ta.value;
        const lineStart = val.lastIndexOf("\n", start - 1) + 1;
        const lineEndIdx = val.indexOf("\n", start);
        const lineEnd = lineEndIdx === -1 ? val.length : lineEndIdx;
        const lineBefore = val.slice(lineStart, start);
        const lineAfter = val.slice(start, lineEnd);

        const m = lineBefore.match(/^([ \t]*)([-*+]\s+\[[ xX]\]\s+|[-*+]\s+|(\d+)\.\s+|>\s+)(.*)$/);
        if (m && !lineAfter.trim()) {
          e.preventDefault();
          const indent = m[1];
          const rawPrefix = m[2];
          const numStr = m[3];
          const body = m[4];
          if (!body.trim()) {
            // 空列表项再按回车：自动清除前缀退出列表
            ta.setRangeText("", lineStart, lineEnd, "end");
          } else {
            let nextPrefix = rawPrefix;
            if (numStr) {
              nextPrefix = `${Number(numStr) + 1}. `;
            } else if (/\[[xX]\]/.test(rawPrefix)) {
              nextPrefix = rawPrefix.replace(/\[[xX]\]/, "[ ]");
            }
            ta.setRangeText(`\n${indent}${nextPrefix}`, start, end, "end");
          }
          ta.dispatchEvent(new Event("input", { bubbles: true }));
          return;
        }
      }
    }

    // 代码块、列表或选中多行时的 Tab / Shift+Tab 缩进
    if (e.key === "Tab" && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const start = ta.selectionStart ?? 0;
      const end = ta.selectionEnd ?? 0;
      const val = ta.value;
      const lineStart = val.lastIndexOf("\n", start - 1) + 1;
      const curLinePrefix = val.slice(lineStart, start);
      const shouldIndent =
        start !== end ||
        e.shiftKey ||
        /^[ \t]*([-*+]|\d+\.)\s/.test(val.slice(lineStart)) ||
        /^[ \t]+$/.test(curLinePrefix) ||
        isInsideCodeFence(val, start);

      if (shouldIndent) {
        e.preventDefault();
        if (start === end && !e.shiftKey) {
          ta.setRangeText("  ", start, end, "end");
        } else {
          const lineEndIdx = val.indexOf("\n", end);
          const blockEnd = lineEndIdx === -1 ? val.length : lineEndIdx;
          const block = val.slice(lineStart, blockEnd);
          const lines = block.split("\n");
          const updated = lines
            .map((ln) => (e.shiftKey ? ln.replace(/^(?: {1,2}|\t)/, "") : `  ${ln}`))
            .join("\n");
          ta.setRangeText(updated, lineStart, blockEnd, "select");
        }
        ta.dispatchEvent(new Event("input", { bubbles: true }));
      }
    }
  });

  // Markdown 工具栏点击事件（格式按钮、隐藏块、模式切换、视图切换、全屏、发帖模板）
  document.addEventListener("click", async (e) => {
    const fmtBtn = e.target.closest(".js-md-format");
    if (fmtBtn) {
      const ta = document.getElementById(fmtBtn.dataset.target);
      if (!ta) return;
      applyMarkdownFormat(ta, fmtBtn.dataset.md);
      const openDrop = fmtBtn.closest(".dropdown-menu");
      if (openDrop) {
        const toggle = openDrop.parentElement?.querySelector('[data-bs-toggle="dropdown"]');
        if (toggle) bootstrap.Dropdown.getInstance(toggle)?.hide();
      }
      return;
    }

    const coinHideBtn = e.target.closest(".js-insert-coin-hide");
    if (coinHideBtn) {
      const ta = document.getElementById(coinHideBtn.dataset.target);
      if (!ta) return;
      const drop = coinHideBtn.closest(".dropdown-menu");
      const coinVal = drop?.querySelector(".js-hidden-coin-val")?.value || "10";
      applyMarkdownFormat(ta, "hide-coin", coinVal);
      const toggle = drop?.parentElement?.querySelector('[data-bs-toggle="dropdown"]');
      if (toggle) bootstrap.Dropdown.getInstance(toggle)?.hide();
      return;
    }

    const modeBtn = e.target.closest(".js-md-mode-toggle");
    if (modeBtn) {
      const shell = modeBtn.closest("[data-md-shell]");
      if (!shell) return;
      const next = shell.dataset.mode === "full" ? "compact" : "full";
      const scope = shell.dataset.scope || "reply";
      document.querySelectorAll(`[data-md-shell][data-scope="${scope}"]`).forEach((s) => {
        applyEditorMode(s, next, s === shell);
      });
      return;
    }

    const viewBtn = e.target.closest(".js-md-set-view");
    if (viewBtn) {
      const shell = viewBtn.closest("[data-md-shell]");
      if (shell) await setEditorView(shell, viewBtn.dataset.view || "write");
      return;
    }

    const quickPrevBtn = e.target.closest(".js-md-quick-preview");
    if (quickPrevBtn) {
      const shell = quickPrevBtn.closest("[data-md-shell]");
      if (shell) {
        const next = shell.dataset.view === "preview" ? "write" : "preview";
        await setEditorView(shell, next);
      }
      return;
    }

    const fsBtn = e.target.closest(".js-md-fullscreen");
    if (fsBtn) {
      const shell = fsBtn.closest("[data-md-shell]");
      if (shell) setEditorFullscreen(shell, !shell.classList.contains("is-fullscreen"));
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
        ensureEditorWritable(ta);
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

    // 关注 / 取消关注用户
    const followUserBtn = e.target.closest(".js-follow-user");
    if (followUserBtn) {
      const uname = followUserBtn.dataset.username;
      withPending(followUserBtn, async () => {
        try {
          const data = await apiFetch(`/api/v1/users/${encodeURIComponent(uname)}/follow`, "POST");
          document.querySelectorAll(`.js-follow-user[data-username="${CSS.escape(uname)}"]`).forEach((btn) => {
            btn.classList.toggle("forum-btn-primary", Boolean(data.followed));
            btn.classList.toggle("forum-btn-ghost", !data.followed);
            btn.classList.remove("border-primary", "text-primary");
            btn.innerHTML = data.followed ? '<i class="bi bi-check2 me-1"></i>已关注' : '<i class="bi bi-plus me-1"></i>关注';
          });
          const cntEl = document.getElementById("profileFollowersCount");
          if (cntEl && typeof data.followers_count === "number") {
            cntEl.textContent = String(data.followers_count);
          }
          document.querySelectorAll(`[data-card-followers="${CSS.escape(uname)}"]`).forEach((el) => {
            if (typeof data.followers_count === "number") el.textContent = String(data.followers_count);
          });
          window.ForumUserCardCache?.updateFollow(uname, data.followed, data.followers_count);
          showToast(data.followed ? `已关注 ${uname}` : `已取消关注 ${uname}`, "success");
        } catch {}
      });
      return;
    }

    // 打开内容举报弹窗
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

  // 提交内容举报表单
  document.getElementById("forumReportForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const submitBtn = e.currentTarget.querySelector('button[type="submit"]');
    withPending(submitBtn, async () => {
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
  });

  // 账号设置页修改登录密码
  document.getElementById("changePasswordForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const submitBtn = form.querySelector('button[type="submit"]');
    const oldPassword = document.getElementById("oldPwdInput").value;
    const newPassword = document.getElementById("newPwdInput").value;
    const confirmInput = document.getElementById("confirmPwdInput");
    const confirmPassword = confirmInput.value;
    if (newPassword !== confirmPassword) {
      showToast("两次输入的新密码不一致", "warning");
      confirmInput?.focus();
      return;
    }
    withPending(submitBtn, async () => {
      try {
        await apiFetch("/api/v1/profile/password", "PUT", {
          old_password: oldPassword,
          new_password: newPassword,
        });
        form.reset();
        showToast("密码修改成功，下次请使用新密码登录", "success");
      } catch {}
    });
  });


  // 发帖与回复草稿自动暂存（写入 localStorage）
  (() => {
    const postForm = document.getElementById("postEditorForm");
    const postDraftKey = postForm && editorDraftKey(postForm);
    if (postDraftKey && !postForm.dataset.editId) {
      const titleEl = document.getElementById("editorTitle");
      const contentEl = document.getElementById("editorContent");
      const tagsEl = document.getElementById("editorTags");
      const statusEl = document.getElementById("postDraftStatus");
      const clearBtn = document.getElementById("btnClearPostDraft");

      try {
        const saved = JSON.parse(localStorage.getItem(postDraftKey) || "null");
        if (saved && (saved.title || saved.content)) {
          if (titleEl && !titleEl.value && saved.title) titleEl.value = saved.title;
          if (contentEl && !contentEl.value && saved.content) contentEl.value = saved.content;
          if (tagsEl && !tagsEl.value && saved.tags) {
            tagsEl.value = saved.tags;
            document.getElementById("postExtraPanel-tags")?.classList.remove("d-none");
            window.syncPostExtraPills?.();
          }
          if (statusEl) statusEl.textContent = "已恢复上次未发布草稿";
          clearBtn?.classList.remove("d-none");
          autoResizeEditor(contentEl);
          syncEditorShellMeta(contentEl?.closest("[data-md-shell]"));
        }
      } catch {}

      const savePostDraft = () => {
        const title = titleEl?.value || "";
        const content = draftContent(contentEl);
        const tags = tagsEl?.value || "";
        const shell = contentEl?.closest("[data-md-shell]");
        if (!title.trim() && !content.trim()) {
          clearEditorDraft(postForm);
          clearBtn?.classList.add("d-none");
          if (statusEl) statusEl.textContent = "";
          syncEditorShellMeta(shell);
          return;
        }
        try {
          localStorage.setItem(postDraftKey, JSON.stringify({ title, content, tags, ts: Date.now() }));
        } catch {
          if (statusEl) statusEl.textContent = "无法保存本地草稿";
          return;
        }
        if (statusEl) statusEl.textContent = "草稿已自动保存";
        clearBtn?.classList.remove("d-none");
        syncEditorShellMeta(shell);
      };

      titleEl?.addEventListener("input", savePostDraft);
      contentEl?.addEventListener("input", savePostDraft);
      tagsEl?.addEventListener("input", savePostDraft);

      clearBtn?.addEventListener("click", () => {
        clearEditorDraft(postForm);
        if (titleEl) titleEl.value = "";
        const shell = contentEl?.closest("[data-md-shell]");
        if (contentEl) {
          contentEl.value = "";
        }
        if (tagsEl) {
          tagsEl.value = "";
          window.syncPostExtraPills?.();
        }
        if (statusEl) statusEl.textContent = "";
        clearBtn.classList.add("d-none");
        if (shell) {
          setEditorView(shell, "write");
          syncEditorShellMeta(shell);
        }
        autoResizeEditor(contentEl);
        showToast("已清空本地草稿", "info");
      });
    }

    const replyForm = document.getElementById("replyForm");
    const replyDraftKey = replyForm && editorDraftKey(replyForm);
    if (replyDraftKey) {
      const ta = document.getElementById("replyTextarea");
      const hint = document.getElementById("replyDraftHint");
      const shell = ta?.closest("[data-md-shell]");
      try {
        const saved = localStorage.getItem(replyDraftKey);
        if (ta && saved && !ta.value) {
          ta.value = saved;
          if (hint) hint.textContent = "已恢复回复草稿";
          autoResizeEditor(ta);
          syncEditorShellMeta(shell);
        }
      } catch {}
      ta?.addEventListener("input", () => {
        const content = draftContent(ta);
        try {
          if (content.trim()) {
            localStorage.setItem(replyDraftKey, content);
            if (hint) hint.textContent = "草稿已自动保存";
          } else {
            localStorage.removeItem(replyDraftKey);
            if (hint) hint.textContent = "";
          }
        } catch {
          if (hint) hint.textContent = "无法保存本地草稿";
        }
        syncEditorShellMeta(shell);
      });
    }
  })();

  // 代码块语法高亮与一键复制按钮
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

  // 自适应智能图片画廊：将连续出现的 2 张及以上纯图片归组为宫格，不破坏图文混排
  function isImageOnlyParagraph(el) {
    if (!el || el.tagName !== "P") return false;
    let hasImg = false;
    for (const node of el.childNodes) {
      if (node.nodeType === Node.TEXT_NODE) {
        if (node.textContent.trim() !== "") return false;
      } else if (node.nodeType === Node.ELEMENT_NODE) {
        if (node.tagName === "IMG") {
          hasImg = true;
        } else if (node.tagName !== "BR") {
          return false;
        }
      }
    }
    return hasImg;
  }

  function enhanceImageGalleries(root) {
    (root || document).querySelectorAll(".forum-post-content").forEach((container) => {
      const children = Array.from(container.children);
      let i = 0;
      while (i < children.length) {
        if (!isImageOnlyParagraph(children[i])) {
          i++;
          continue;
        }
        const run = [children[i]];
        let j = i + 1;
        while (j < children.length && isImageOnlyParagraph(children[j])) {
          run.push(children[j]);
          j++;
        }
        const imgs = [];
        run.forEach((p) => p.querySelectorAll("img").forEach((im) => imgs.push(im)));
        if (imgs.length >= 2) {
          const grid = document.createElement("div");
          const colClass = imgs.length === 2 ? "cols-2" : imgs.length === 4 ? "cols-4" : "cols-3";
          grid.className = `forum-img-grid ${colClass}`;
          imgs.forEach((im) => {
            const cell = document.createElement("div");
            cell.className = "forum-img-cell";
            cell.appendChild(im);
            grid.appendChild(cell);
          });
          run[0].before(grid);
          run.forEach((p) => p.remove());
        }
        i = j;
      }
    });
  }
  enhanceImageGalleries(document);

  // 图片灯箱预览、自有主题与回复编辑删除、最佳答案采纳、回收站与友链交互
  let lightboxImages = [];
  let lightboxIndex = 0;
  function renderLightboxAt(idx) {
    if (!lightboxImages.length) return;
    lightboxIndex = (idx + lightboxImages.length) % lightboxImages.length;
    const src = lightboxImages[lightboxIndex];
    const imgEl = document.getElementById("lightboxImg");
    const linkEl = document.getElementById("lightboxOrigLink");
    const counterEl = document.getElementById("lightboxCounter");
    const prevBtn = document.getElementById("lightboxPrevBtn");
    const nextBtn = document.getElementById("lightboxNextBtn");
    if (imgEl) imgEl.src = src;
    if (linkEl) linkEl.href = src;
    const multi = lightboxImages.length > 1;
    if (counterEl) {
      counterEl.textContent = `${lightboxIndex + 1} / ${lightboxImages.length}`;
      counterEl.classList.toggle("d-none", !multi);
    }
    prevBtn?.classList.toggle("d-none", !multi);
    nextBtn?.classList.toggle("d-none", !multi);
  }
  document.getElementById("lightboxPrevBtn")?.addEventListener("click", () => renderLightboxAt(lightboxIndex - 1));
  document.getElementById("lightboxNextBtn")?.addEventListener("click", () => renderLightboxAt(lightboxIndex + 1));
  document.addEventListener("keydown", (e) => {
    const modalEl = document.getElementById("forumLightboxModal");
    if (!modalEl || !modalEl.classList.contains("show") || lightboxImages.length <= 1) return;
    if (e.key === "ArrowLeft") renderLightboxAt(lightboxIndex - 1);
    if (e.key === "ArrowRight") renderLightboxAt(lightboxIndex + 1);
  });

  document.addEventListener("click", async (e) => {
    const img = e.target.closest(".forum-post-content img");
    if (img) {
      const modalEl = document.getElementById("forumLightboxModal");
      if (modalEl) {
        const scope = img.closest(".forum-post-content") || document;
        const list = Array.from(scope.querySelectorAll("img"))
          .map((el) => el.getAttribute("src") || "")
          .filter(Boolean);
        const src = img.getAttribute("src") || "";
        lightboxImages = list.length ? list : [src];
        const idx = lightboxImages.indexOf(src);
        renderLightboxAt(idx >= 0 ? idx : 0);
        bootstrap.Modal.getOrCreateInstance(modalEl).show();
      }
      return;
    }

    const delThreadBtn = e.target.closest(".js-delete-own-thread");
    if (delThreadBtn) {
      if (delThreadBtn.disabled || delThreadBtn.dataset.pending === "1") return;
      const title = delThreadBtn.dataset.title || `#${delThreadBtn.dataset.id}`;
      const ok = await showConfirmModal({
        title: "确认删除主题",
        message: `确定要删除你的主题《${title}》吗？删除后前台将不再可见。`,
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      await withPending(delThreadBtn, async () => {
        try {
          const data = await apiFetch(`/api/v1/threads/${delThreadBtn.dataset.id}`, "DELETE");
          delThreadBtn.dataset.keepDisabled = "1";
          flashTip("主题已删除", "success");
          window.location.href = data?.board_slug ? `/b/${data.board_slug}` : "/";
        } catch {}
      });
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
      if (delReplyBtn.disabled || delReplyBtn.dataset.pending === "1") return;
      const ok = await showConfirmModal({
        title: "确认删除回复",
        message: `确定要删除你的 #${delReplyBtn.dataset.floor} 楼回复吗？`,
        confirmText: "确认删除",
        danger: true,
      });
      if (!ok) return;
      await withPending(delReplyBtn, async () => {
        try {
          await apiFetch(`/api/v1/replies/${delReplyBtn.dataset.replyId}`, "DELETE");
          delReplyBtn.dataset.keepDisabled = "1";
          flashTip("回复已删除", "success");
          window.location.reload();
        } catch {}
      });
      return;
    }

    const acceptBtn = e.target.closest(".js-accept-answer");
    if (acceptBtn) {
      if (acceptBtn.disabled || acceptBtn.dataset.pending === "1") return;
      const replyID = Number(acceptBtn.dataset.replyId || 0);
      const bounty = Number(acceptBtn.dataset.bounty || 0);
      const ok = await showConfirmModal({
        title: replyID > 0 ? "采纳为最佳答案" : "取消最佳答案",
        message: replyID === 0
          ? "确定要取消当前的最佳答案标记吗？"
          : bounty > 0
            ? `确定采纳这条回复吗？采纳后将立即向答主发放 ${bounty} 酷币，无法撤销。`
            : "确定将这条回复采纳为最佳答案吗？",
        confirmText: replyID > 0 ? "确认采纳" : "确认取消",
        danger: false,
      });
      if (!ok) return;
      await withPending(acceptBtn, async () => {
        try {
          await apiFetch(`/api/v1/threads/${acceptBtn.dataset.threadId}/accept`, "POST", { reply_id: replyID });
          acceptBtn.dataset.keepDisabled = "1";
          flashTip(replyID > 0 ? "已采纳为最佳答案！" : "已取消最佳答案标记", "success");
          window.location.reload();
        } catch {}
      });
      return;
    }

  });

  document.getElementById("editReplyForm")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    if (form.dataset.submitting === "1") return;
    const submitBtn = form.querySelector('button[type="submit"]');
    const id = document.getElementById("editReplyId").value;
    const ta = document.getElementById("editReplyContent");
    if (hasPendingEditorUpload(ta)) return;
    const content = ta?.value.trim() || "";
    if (!content) {
      ensureEditorWritable(ta);
      showToast("回复内容不能为空", "warning");
      ta?.focus();
      return;
    }
    form.dataset.submitting = "1";
    let navigated = false;
    withPending(submitBtn, async () => {
      try {
        await apiFetch(`/api/v1/replies/${id}`, "PUT", { content });
        navigated = true;
        if (submitBtn) submitBtn.dataset.keepDisabled = "1";
        bootstrap.Modal.getInstance(document.getElementById("editReplyModal"))?.hide();
        flashTip("回复修改已保存", "success");
        window.location.reload();
      } catch {
      } finally {
        if (!navigated) delete form.dataset.submitting;
      }
    }, "保存中...");
  });


  // 自定义头像上传（扣除酷币后立即生效）
  const avatarBtn = document.getElementById("btnUploadCustomAvatar");
  const avatarInput = document.getElementById("customAvatarFileInput");
  avatarBtn?.addEventListener("click", () => {
    if (!avatarInput || avatarBtn.disabled) return;
    avatarInput.value = "";
    avatarInput.click();
  });
  avatarInput?.addEventListener("change", async () => {
    const file = avatarInput.files?.[0];
    if (!file) return;
    if (!ALLOWED_EDITOR_IMAGE_TYPES.has(file.type)) {
      showToast("仅支持 JPG / PNG / GIF / WebP 格式图片", "warning");
      return;
    }
    const maxAvatarMB = Number(document.body.dataset.maxAvatarMb || 2);
    if (file.size > maxAvatarMB * 1024 * 1024) {
      showToast(`头像图片不能超过 ${maxAvatarMB}MB`, "warning");
      return;
    }
    const cost = Number(avatarBtn?.dataset.cost || 0);
    if (cost > 0) {
      const ok = await showConfirmModal({
        title: "确认上传自定义头像",
        message: `上传自定义头像将消耗 ${cost} 酷币并立即生效，确定继续吗？`,
        confirmText: `消耗 ${cost} 酷币上传`,
        danger: false,
      });
      if (!ok) return;
    }
    const formData = new FormData();
    formData.append("file", file);
    showToast("正在上传自定义头像...", "info");
    await withPending(avatarBtn, async () => {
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
        if (avatarBtn) avatarBtn.dataset.keepDisabled = "1";
        flashTip(
          json.data?.coins_spent > 0
            ? `自定义头像更换成功！已消耗 ${json.data.coins_spent} 酷币`
            : "自定义头像更换成功！",
          "success"
        );
        window.location.reload();
      } catch {
        showToast("头像上传失败，请稍后重试", "error");
      }
    });
  });

  // 个人主页封面选择与自定义上传
  (() => {
    const modalEl = document.getElementById("profileCoverModal");
    const previewEl = document.getElementById("coverModalPreview");
    const posSlider = document.getElementById("coverPosYSlider");
    const posVal = document.getElementById("coverPosYVal");
    const selectedInput = document.getElementById("selectedCoverInput");
    const saveBtn = document.getElementById("btnSaveProfileCover");
    const uploadBtn = document.getElementById("btnUploadCustomCover");
    const uploadInput = document.getElementById("customCoverFileInput");
    if (!previewEl) return;

    const resetCoverModalState = () => {
      const initCover = previewEl.dataset.initialCover || "";
      const initPosY = Number(previewEl.dataset.initialPosy || 50);
      previewEl.style.backgroundImage = initCover ? `url('${initCover}')` : "";
      previewEl.style.backgroundPosition = `center ${initPosY}%`;
      if (selectedInput) selectedInput.value = initCover;
      if (posSlider) posSlider.value = String(initPosY);
      if (posVal) posVal.textContent = `${initPosY}%`;
      document.querySelectorAll("#coverPickerGrid .forum-cover-pick").forEach((b) => {
        b.classList.toggle("active", (b.dataset.cover || "") === initCover);
      });
    };
    modalEl?.addEventListener("hidden.bs.modal", resetCoverModalState);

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

    saveBtn?.addEventListener("click", () => {
      const cover = selectedInput?.value || "";
      const posY = Number(posSlider?.value || 50);
      withPending(saveBtn, async () => {
        try {
          await apiFetch("/api/v1/profile/cover", "PUT", {
            cover,
            cover_pos_y: posY,
          });
          if (saveBtn) saveBtn.dataset.keepDisabled = "1";
          flashTip("个人主页封面已更新", "success");
          window.location.reload();
        } catch {}
      });
    });

    uploadBtn?.addEventListener("click", () => {
      if (!uploadInput || uploadBtn.disabled) return;
      uploadInput.value = "";
      uploadInput.click();
    });

    uploadInput?.addEventListener("change", async () => {
      const file = uploadInput.files?.[0];
      if (!file) return;
      if (!ALLOWED_EDITOR_IMAGE_TYPES.has(file.type)) {
        showToast("仅支持 JPG / PNG / GIF / WebP 格式图片", "warning");
        return;
      }
      const maxCoverMB = Number(document.body.dataset.maxCoverMb || 5);
      if (file.size > maxCoverMB * 1024 * 1024) {
        showToast(`封面图片不能超过 ${maxCoverMB}MB`, "warning");
        return;
      }
      const cost = Number(uploadBtn?.dataset.cost || 0);
      if (cost > 0) {
        const ok = await showConfirmModal({
          title: "确认上传自定义封面",
          message: `上传自定义主页封面将消耗 ${cost} 酷币并立即生效，确定继续吗？`,
          confirmText: `消耗 ${cost} 酷币上传`,
          danger: false,
        });
        if (!ok) return;
      }
      const formData = new FormData();
      formData.append("file", file);
      formData.append("cover_pos_y", String(Number(posSlider?.value || 50)));
      showToast("正在上传自定义封面...", "info");
      if (saveBtn) saveBtn.disabled = true;
      let reloaded = false;
      await withPending(uploadBtn, async () => {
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
          reloaded = true;
          if (uploadBtn) uploadBtn.dataset.keepDisabled = "1";
          flashTip(
            json.data?.coins_spent > 0
              ? `自定义封面更换成功！已消耗 ${json.data.coins_spent} 酷币`
              : "自定义封面更换成功！",
            "success"
          );
          window.location.reload();
        } catch {
          showToast("封面上传失败，请稍后重试", "error");
        } finally {
          if (!reloaded && saveBtn) saveBtn.disabled = false;
        }
      });
    });
  })();

  // 佩戴社区成就与置顶主页代表作
  document.addEventListener("click", (e) => {
    const achCard = e.target.closest(".js-equip-achievement");
    if (achCard) {
      const code = achCard.dataset.code || "";
      withPending(achCard, async () => {
        try {
          await apiFetch("/api/v1/profile/achievement/equip", "POST", { code });
          achCard.dataset.keepDisabled = "1";
          flashTip(code ? "已佩戴该社区成就" : "已取消佩戴成就", "success");
          if (window.location.pathname === "/settings") {
            window.location.hash = "#tab-honor";
          }
          window.location.reload();
        } catch {}
      });
      return;
    }

    const lockedAch = e.target.closest(".js-own-ach-grid .forum-ach-tile.locked");
    if (lockedAch) {
      showToast("尚未解锁该成就，达成解锁条件后即可点击佩戴", "warning");
      return;
    }

    const pinBtn = e.target.closest(".js-pin-profile-thread");
    if (pinBtn) {
      const tid = Number(pinBtn.dataset.threadId || 0);
      withPending(pinBtn, async () => {
        try {
          await apiFetch("/api/v1/profile/pin-thread", "PUT", { thread_id: tid > 0 ? tid : null });
          pinBtn.dataset.keepDisabled = "1";
          flashTip(tid > 0 ? "已置顶为主页代表作" : "已取消代表作置顶", "success");
          window.location.reload();
        } catch {}
      });
    }
  });

  // 编辑器表情选择面板
  (() => {
    // 社区常用表情列表（平铺展示，不区分明暗主题）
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
          ensureEditorWritable(ta);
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

  // 点击头像或用户名弹出的个人信息卡片
  (() => {
    const cache = new Map();
    let cardEl = null;
    let activeTrigger = null;
    let reqSeq = 0;

    window.ForumUserCardCache = {
      updateFollow(username, followed, followersCount) {
        const item = cache.get(username);
        if (item) {
          item.is_following = Boolean(followed);
          if (typeof followersCount === "number") item.followers_count = followersCount;
        }
      },
    };

    function closeCard(restoreFocus = false) {
      if (cardEl) {
        cardEl.remove();
        cardEl = null;
      }
      if (restoreFocus && activeTrigger) {
        activeTrigger.focus({ preventScroll: true });
      }
      activeTrigger = null;
    }

    function positionCard(trigger) {
      if (!cardEl || !trigger) return;
      const rect = trigger.getBoundingClientRect();
      const scrollX = window.scrollX;
      const scrollY = window.scrollY;
      const cardW = cardEl.offsetWidth || 312;
      const cardH = cardEl.offsetHeight || 250;
      const margin = 12;

      let left = rect.left + scrollX;
      const maxLeft = scrollX + document.documentElement.clientWidth - cardW - margin;
      if (left > maxLeft) left = Math.max(scrollX + margin, maxLeft);

      let top = rect.bottom + scrollY + 8;
      const viewportBottom = scrollY + window.innerHeight;
      if (top + cardH > viewportBottom - margin && rect.top - cardH - 8 > margin) {
        top = rect.top + scrollY - cardH - 8;
      }

      cardEl.style.left = `${Math.round(left)}px`;
      cardEl.style.top = `${Math.round(top)}px`;
    }

    function renderCardBadges(d) {
      const parts = [];
      if (d.is_admin) {
        parts.push(`<span class="f-staff-admin"><i class="bi bi-shield-check" aria-hidden="true"></i>管理员</span>`);
      } else if (Array.isArray(d.moderated_boards) && d.moderated_boards.length > 0) {
        const names = d.moderated_boards.map((b) => b.name).join("、");
        parts.push(`<span class="f-staff-mod" title="负责版块：${escHTML(names)}"><i class="bi bi-patch-check-fill" aria-hidden="true"></i>版主</span>`);
      }
      if (d.level_label) {
        const lvIcon = d.level_badge_icon ? `<i class="bi ${escHTML(d.level_badge_icon)} me-1"></i>` : "";
        parts.push(`<span class="forum-lv-badge ${escHTML(d.level_badge_class || "")}">${lvIcon}${escHTML(d.level_label)}</span>`);
      }
      if (d.medal && d.medal.name) {
        let iconHTML = "";
        if (d.medal.show_icon) {
          let inner = `<span>${escHTML(d.medal.icon)}</span>`;
          if (d.medal.icon_type === "image") {
            inner = `<img src="${escHTML(d.medal.icon)}" alt="">`;
          } else if (d.medal.icon_type === "bi") {
            inner = `<i class="bi ${escHTML(d.medal.icon)}"></i>`;
          }
          iconHTML = `<span class="forum-medal-pill-icon">${inner}</span>`;
        }
        const tip = d.medal.description ? `${d.medal.name}：${d.medal.description}` : d.medal.name;
        parts.push(`<span class="forum-medal-pill ${escHTML(d.medal.badge_class || "")}" title="${escHTML(tip)}">${iconHTML}<span>${escHTML(d.medal.name)}</span></span>`);
      }
      return parts.join("");
    }

    function renderCardInner(d) {
      const profileURL = `/u/${encodeURIComponent(d.username)}`;
      const dmURL = `/notifications?tab=messages&to=${encodeURIComponent(d.username)}`;
      const bioHTML = d.bio
        ? `<p class="forum-user-card-bio">${escHTML(d.bio)}</p>`
        : `<p class="forum-user-card-bio text-muted">这位坛友很低调，暂未填写个人简介。</p>`;

      let actionsHTML = "";
      if (d.is_self) {
        actionsHTML = `
          <a href="${profileURL}" class="btn btn-sm forum-btn-primary">我的主页</a>
          <a href="/settings" class="btn btn-sm forum-btn-ghost">账号设置</a>`;
      } else {
        const followCls = d.is_following ? "forum-btn-primary" : "forum-btn-ghost";
        const followText = d.is_following ? '<i class="bi bi-check2 me-1"></i>已关注' : '<i class="bi bi-plus me-1"></i>关注';
        actionsHTML = `
          <button type="button" class="btn btn-sm ${followCls} js-follow-user" data-username="${escHTML(d.username)}">${followText}</button>
          <a href="${dmURL}" class="btn btn-sm forum-btn-ghost">发私信</a>
          <a href="${profileURL}" class="btn btn-sm forum-btn-ghost" title="访问个人主页" aria-label="访问个人主页" style="flex:0 0 auto;padding-inline:10px;"><i class="bi bi-box-arrow-up-right"></i></a>`;
      }

      return `
        <div class="forum-user-card-cover" style="background-image:url('${escHTML(d.cover_url)}');background-position:center ${Number(d.cover_pos_y ?? 50)}%;">
          <button type="button" class="forum-user-card-close js-close-user-card" aria-label="关闭名片"><i class="bi bi-x-lg"></i></button>
        </div>
        <div class="forum-user-card-body">
          <div class="forum-user-card-top">
            <a href="${profileURL}">
              <img src="${escHTML(d.avatar_url)}" alt="${escHTML(d.username)}" class="forum-user-card-avatar">
            </a>
            <span class="forum-user-card-no">No.${Number(d.id || 0)}</span>
          </div>
          <a href="${profileURL}" class="forum-user-card-name">${escHTML(d.username)}</a>
          <div class="forum-user-card-badges">${renderCardBadges(d)}</div>
          ${bioHTML}
          <div class="forum-user-card-joined">加入于 ${escHTML(d.joined_at || "")}</div>
          <div class="forum-user-card-stats">
            <div><div class="forum-user-card-stat-val">${Number(d.threads_count || 0)}</div><div class="forum-user-card-stat-lbl">主题</div></div>
            <div><div class="forum-user-card-stat-val">${Number(d.replies_count || 0)}</div><div class="forum-user-card-stat-lbl">回复</div></div>
            <div><div class="forum-user-card-stat-val" data-card-followers="${escHTML(d.username)}">${Number(d.followers_count || 0)}</div><div class="forum-user-card-stat-lbl">粉丝</div></div>
            <div><div class="forum-user-card-stat-val">${Number(d.reputation || 0)}</div><div class="forum-user-card-stat-lbl">威望</div></div>
          </div>
          <div class="forum-user-card-actions">${actionsHTML}</div>
        </div>`;
    }

    document.addEventListener("click", async (e) => {
      if (e.target.closest(".js-close-user-card")) {
        closeCard(true);
        return;
      }

      const trigger = e.target.closest(".js-user-card-trigger");
      if (trigger) {
        // 保留按住 Cmd/Ctrl/Shift 或鼠标中键新标签打开主页的原生浏览器体验
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) {
          return;
        }
        e.preventDefault();
        e.stopPropagation();

        if (cardEl && activeTrigger === trigger) {
          closeCard(false);
          return;
        }

        const username = (trigger.dataset.username || "").trim();
        if (!username) return;

        closeCard(false);
        activeTrigger = trigger;

        const pop = document.createElement("div");
        pop.className = "forum-user-popover";
        pop.setAttribute("role", "dialog");
        pop.setAttribute("aria-label", `${username} 的个人信息卡片`);

        if (cache.has(username)) {
          pop.innerHTML = renderCardInner(cache.get(username));
          document.body.appendChild(pop);
          cardEl = pop;
          positionCard(trigger);
          return;
        }

        pop.innerHTML = `<div class="p-4 text-center text-muted small"><div class="spinner-border spinner-border-sm me-2" role="status" aria-hidden="true"></div>正在加载名片...</div>`;
        document.body.appendChild(pop);
        cardEl = pop;
        positionCard(trigger);

        const seq = ++reqSeq;
        try {
          const data = await apiFetch(`/api/v1/users/${encodeURIComponent(username)}/card`, "GET");
          cache.set(username, data);
          if (seq !== reqSeq || !cardEl || activeTrigger !== trigger) return;
          cardEl.innerHTML = renderCardInner(data);
          positionCard(trigger);
        } catch {
          if (seq === reqSeq) closeCard(false);
        }
        return;
      }

      if (cardEl && !e.target.closest(".forum-user-popover")) {
        closeCard(false);
      }
    });

    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && cardEl) {
        closeCard(true);
      }
    });

    window.addEventListener("resize", () => {
      if (cardEl && activeTrigger) positionCard(activeTrigger);
    }, { passive: true });
  })();

  // 顶部搜索框 "/" 快捷键聚焦 & Esc 失焦
  (() => {
    const searchInput = document.querySelector(".forum-search-input");
    if (!searchInput) return;
    document.addEventListener("keydown", (e) => {
      if (e.key === "/" && !e.ctrlKey && !e.metaKey && !e.altKey) {
        if (document.querySelector(".modal.show")) return;
        const tag = (document.activeElement && document.activeElement.tagName) || "";
        if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || (document.activeElement && document.activeElement.isContentEditable)) {
          return;
        }
        e.preventDefault();
        searchInput.focus();
        searchInput.select();
      } else if (e.key === "Escape" && document.activeElement === searchInput) {
        searchInput.blur();
      }
    });
  })();

  // 长页面轻量“返回顶部”浮动按钮
  (() => {
    const btn = document.getElementById("forumBackTop");
    if (!btn) return;

    let ticking = false;
    const toggle = () => {
      btn.classList.toggle("is-visible", window.scrollY > 400);
      ticking = false;
    };
    toggle();
    window.addEventListener("scroll", () => {
      if (!ticking) {
        ticking = true;
        window.requestAnimationFrame(toggle);
      }
    }, { passive: true });

    btn.addEventListener("click", () => {
      window.scrollTo({ top: 0, behavior: "smooth" });
    });
  })();

  // 顶部导航滚动吸顶状态同步
  (() => {
    const header = document.getElementById("forumHeader");
    if (header) {
      let ticking = false;
      const syncScroll = () => {
        header.classList.toggle("is-scrolled", window.scrollY > 18);
        ticking = false;
      };
      syncScroll();
      window.addEventListener("scroll", () => {
        if (!ticking) {
          ticking = true;
          window.requestAnimationFrame(syncScroll);
        }
      }, { passive: true });
    }
  })();

  // 顶部全局加载进度条（跨页无缝衔接 + 站内跳转 / 表单提交 / 手动调用）
  (() => {
    const bar = document.getElementById("forumTopProgress");
    if (!bar) return;

    // 跨页跳转加载进度条的待完成状态标记键名（写入 sessionStorage）
    const NAV_KEY = "kb_top_progress_pending";
    let timer = null;
    let hideTimer = null;
    let resetTimer = null;
    let resumeFrame = null;
    let progress = 0;

    const cancelCompletion = () => {
      clearTimeout(hideTimer);
      clearTimeout(resetTimer);
      if (resumeFrame !== null) {
        window.cancelAnimationFrame(resumeFrame);
        resumeFrame = null;
      }
    };

    const start = (persist = false) => {
      clearInterval(timer);
      cancelCompletion();
      if (persist) {
        try { sessionStorage.setItem(NAV_KEY, String(Date.now())); } catch (_) {}
      }
      progress = 22;
      bar.style.transition = "none";
      bar.style.width = "0%";
      bar.classList.add("is-active");
      bar.offsetWidth;
      bar.style.transition = "";
      bar.style.width = `${progress}%`;

      timer = setInterval(() => {
        progress += Math.max(1.5, (90 - progress) * 0.14);
        if (progress >= 90) {
          progress = 90;
          clearInterval(timer);
        }
        bar.style.width = `${progress}%`;
      }, 160);
    };

    const finish = (delay) => {
      clearInterval(timer);
      cancelCompletion();
      if (!bar.classList.contains("is-active")) return;
      bar.style.width = "100%";
      hideTimer = setTimeout(() => {
        bar.classList.remove("is-active");
        resetTimer = setTimeout(() => {
          bar.style.width = "0%";
        }, 260);
      }, delay);
    };
    const done = () => finish(180);

    // 新页面加载时：若来自站内跳转，无缝从 60% 冲刺到 100% 后淡出
    const resumeFinish = () => {
      let ts = 0;
      try {
        ts = Number(sessionStorage.getItem(NAV_KEY) || 0);
        sessionStorage.removeItem(NAV_KEY);
      } catch (_) {}
      if (!ts || Date.now() - ts > 15000) return;

      bar.style.transition = "none";
      bar.style.width = "60%";
      bar.classList.add("is-active");
      bar.offsetWidth;
      bar.style.transition = "";
      resumeFrame = window.requestAnimationFrame(() => {
        resumeFrame = null;
        finish(200);
      });
    };

    resumeFinish();

    window.ForumProgress = { start: () => start(false), done };

    // 拦截同源页面跳转链接
    document.addEventListener("click", (e) => {
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      const link = e.target.closest("a[href]");
      if (!link || link.target === "_blank" || link.hasAttribute("download")) return;
      const href = link.getAttribute("href");
      if (!href || href.startsWith("#") || href.startsWith("javascript:") || href.startsWith("mailto:")) return;
      try {
        const url = new URL(link.href, window.location.href);
        if (url.origin === window.location.origin && (url.pathname !== window.location.pathname || url.search !== window.location.search)) {
          start(true);
        }
      } catch (_) {}
    });

    // 拦截常规表单提交
    document.addEventListener("submit", (e) => {
      if (!e.defaultPrevented) start(true);
    });

    // 浏览器后退/bfcache 恢复时自动收尾
    window.addEventListener("pageshow", (e) => {
      if (e.persisted) done();
    });
  })();

  // 顶部通知铃铛快捷浮层（按需拉取 + 全部已读）
  (() => {
    const dropdown = document.getElementById("headerNotifDropdown");
    const listEl = document.getElementById("headerNotifList");
    const readAllBtn = document.getElementById("headerNotifReadAll");
    if (!dropdown || !listEl) return;

    let hasLoadedOnce = false;
    let recentRequest = null;

    const loadRecent = async () => {
      if (recentRequest) return;
      const request = new AbortController();
      recentRequest = request;
      if (!hasLoadedOnce) {
        listEl.innerHTML = '<div class="text-center py-4 small text-muted">加载中...</div>';
      }
      try {
        const res = await fetch("/api/v1/notifications/recent", {
          credentials: "same-origin",
          signal: request.signal,
        });
        const json = await res.json();
        if (recentRequest !== request) return;
        if (!res.ok || json?.code !== 0 || !Array.isArray(json.data?.items)) {
          throw new Error("加载通知失败");
        }
        const { items } = json.data;
        if (!items.length) {
          listEl.innerHTML = '<div class="text-center py-4 small text-muted"><i class="bi bi-bell-slash d-block fs-5 mb-1 opacity-50"></i>暂无新消息</div>';
        } else {
          listEl.innerHTML = items.map((it) => `
            <a href="${escHTML(it.link || "/notifications")}" class="forum-notif-menu-item ${it.is_read ? "is-read" : ""}">
              <span class="forum-notif-menu-dot" aria-hidden="true"></span>
              <div class="min-w-0 flex-grow-1">
                ${it.title ? `<div class="forum-notif-menu-title">${escHTML(it.title)}</div>` : ""}
                ${it.content ? `<div class="forum-notif-menu-desc">${escHTML(it.content)}</div>` : ""}
                <div class="forum-notif-menu-time">${escHTML(it.created_at)}</div>
              </div>
            </a>
          `).join("");
        }
        hasLoadedOnce = true;
      } catch (_) {
        if (recentRequest === request && !hasLoadedOnce) {
          listEl.innerHTML = '<div class="text-center py-4 small text-muted">加载失败，请重新打开通知重试</div>';
        }
      } finally {
        if (recentRequest === request) recentRequest = null;
      }
    };

    dropdown.addEventListener("show.bs.dropdown", loadRecent);

    readAllBtn?.addEventListener("click", async () => {
      if (readAllBtn.disabled) return;
      readAllBtn.disabled = true;
      try {
        const data = await apiFetch("/api/v1/notifications/read-all", "POST");
        recentRequest?.abort();
        recentRequest = null;
        listEl.querySelectorAll(".forum-notif-menu-item").forEach((el) => el.classList.add("is-read"));
        document.querySelectorAll(".forum-notify-item.unread").forEach((el) => el.classList.remove("unread"));
        document.querySelectorAll(".js-unread-badge, .js-mark-one-read").forEach((el) => el.remove());
        syncUnreadBadges(data.unread_count);
        if (!hasLoadedOnce) loadRecent();
      } catch (_) {
      } finally {
        readAllBtn.disabled = false;
      }
    });
  })();

  // 首页站点公告条：按公告内容记住关闭状态，新公告发布后自动恢复展示
  (() => {
    const bar = document.getElementById("forumAnnouncementBar");
    if (!bar) return;
    const STORAGE_KEY = "kubbs_dismissed_announce_v1";
    const text = (bar.dataset.announceText || "").trim();
    try {
      if (text && localStorage.getItem(STORAGE_KEY) === text) {
        bar.hidden = true;
        return;
      }
    } catch (_) {}
    document.getElementById("btnDismissAnnouncement")?.addEventListener("click", () => {
      bar.hidden = true;
      try {
        if (text) localStorage.setItem(STORAGE_KEY, text);
      } catch (_) {}
    });
  })();

  // 问答同问、追加悬赏与引用对话链抽屉交互
  document.addEventListener("click", async (e) => {
    // 问答同问：一键标记/取消同问
    const meTooBtn = e.target.closest("#btnMeTooThread");
    if (meTooBtn) {
      const threadID = meTooBtn.dataset.threadId;
      withPending(meTooBtn, async () => {
        try {
          const data = await apiFetch(`/api/v1/threads/${threadID}/me-too`, "POST", { add_coins: 0 });
          meTooBtn.classList.toggle("is-active", Boolean(data.me_tooed));
          meTooBtn.setAttribute("aria-pressed", String(Boolean(data.me_tooed)));
          const icon = meTooBtn.querySelector(".bi");
          if (icon) {
            icon.classList.toggle("bi-hand-index-thumb-fill", Boolean(data.me_tooed));
            icon.classList.toggle("bi-hand-index-thumb", !data.me_tooed);
          }
          const lbl = meTooBtn.querySelector("[data-metoo-label]");
          if (lbl) lbl.textContent = data.me_tooed ? "已同问" : "同问";
          const cntEl = document.getElementById("threadMeTooCount");
          if (cntEl) cntEl.textContent = String(data.me_too_count ?? 0);
          showToast(data.me_tooed ? "已标记同问，采纳最佳答案时会自动通知你" : "已取消同问", "success");
        } catch {}
      });
      return;
    }

    // 问答同问并顺手追加悬赏酷币
    const boostBtn = e.target.closest(".js-boost-bounty");
    if (boostBtn && !boostBtn.disabled) {
      const threadID = boostBtn.dataset.threadId;
      const amount = Number(boostBtn.dataset.amount || 0);
      const toggleBtn = boostBtn.closest(".dropdown")?.querySelector('[data-bs-toggle="dropdown"]');
      if (toggleBtn) bootstrap.Dropdown.getInstance(toggleBtn)?.hide();
      const ok = await showConfirmModal({
        title: "同问并追加悬赏",
        message: `确认追加 ${amount} 酷币到本帖悬赏池吗？楼主采纳最佳答案后赏金将发放给答主，并自动通知你查看答案。`,
        confirmText: `确认追加 ${amount} 酷币`,
        danger: false,
      });
      if (!ok) return;
      boostBtn.disabled = true;
      try {
        const data = await apiFetch(`/api/v1/threads/${threadID}/me-too`, "POST", { add_coins: amount });
        flashTip(`已同问并追加 +${amount} 酷币悬赏（当前悬赏池 ${data.bounty_coins} 酷币）`, "success");
        window.location.reload();
      } catch {
        boostBtn.disabled = false;
      }
      return;
    }

    // 查看引用对话链抽屉
    const dlgBtn = e.target.closest(".js-open-dialogue");
    if (dlgBtn) {
      const replyID = dlgBtn.dataset.replyId;
      const modalEl = document.getElementById("replyDialogueModal");
      const bodyEl = document.getElementById("replyDialogueBody");
      const countEl = document.getElementById("replyDialogueCount");
      if (!modalEl || !bodyEl || !replyID) return;
      bodyEl.innerHTML = `<div class="text-center text-muted small py-4">正在加载对话上下文...</div>`;
      if (countEl) countEl.textContent = "";
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      try {
        const data = await apiFetch(`/api/v1/replies/${replyID}/dialogue`, "GET");
        const msgs = data.messages || [];
        const threadID = data.thread_id;
        if (countEl) countEl.textContent = `${msgs.length} 条`;
        if (!msgs.length) {
          bodyEl.innerHTML = `<div class="text-center text-muted small py-4">暂无关联对话</div>`;
          return;
        }
        bodyEl.innerHTML = `<div class="forum-dialogue-list">${msgs.map((m) => `
          <div class="forum-dialogue-item ${m.is_current ? "is-current" : ""}">
            <img src="${escHTML(m.author_avatar_url)}" alt="" class="forum-dialogue-avatar forum-avatar-img">
            <div class="min-w-0">
              <div class="forum-dialogue-head">
                <div class="d-flex align-items-center flex-wrap gap-1">
                  <a href="/u/${encodeURIComponent(m.author_username)}" class="forum-dialogue-author">${escHTML(m.author_username)}</a>
                  ${m.is_op ? `<span class="forum-reply-op-badge">楼主</span>` : ""}
                  ${m.quote_floor_num ? `<span class="forum-dialogue-reply-to">回复 #${m.quote_floor_num}楼</span>` : ""}
                </div>
                <div class="d-flex align-items-center gap-2 flex-shrink-0">
                  <span class="small text-muted">${escHTML(m.created_at_text)}</span>
                  <a href="/t/${threadID}?floor=${m.floor_num}#floor-${m.floor_num}" class="forum-reply-floor-pill js-dialogue-jump" data-floor="${m.floor_num}">#${m.floor_num}楼</a>
                </div>
              </div>
              ${m.deleted
                ? `<div class="forum-reply-deleted-body" role="note"><i class="bi bi-slash-circle" aria-hidden="true"></i><span>这条回复已被作者删除</span></div>`
                : `<div class="forum-post-content forum-dialogue-body">${m.content_html || ""}</div>`
              }
            </div>
          </div>
        `).join("")}</div>`;
      } catch {
        bodyEl.innerHTML = `<div class="text-center text-muted small py-4">加载对话失败，请稍后重试</div>`;
      }
      return;
    }

    // 对话抽屉内点击楼层号：同页平滑跳转，跨页则正常导航
    const dlgJump = e.target.closest(".js-dialogue-jump");
    if (dlgJump) {
      const floorNum = dlgJump.dataset.floor;
      const targetEl = document.getElementById(`floor-${floorNum}`);
      if (targetEl) {
        e.preventDefault();
        const modalEl = document.getElementById("replyDialogueModal");
        if (modalEl) bootstrap.Modal.getInstance(modalEl)?.hide();
        history.replaceState?.(null, "", `#floor-${floorNum}`);
        targetEl.scrollIntoView({ behavior: "smooth", block: "center" });
        targetEl.classList.remove("is-highlighted");
        void targetEl.offsetWidth;
        targetEl.classList.add("is-highlighted");
        setTimeout(() => targetEl.classList.remove("is-highlighted"), 1800);
      }
    }
  });
})();
