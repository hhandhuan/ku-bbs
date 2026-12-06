(() => {
  "use strict";

  const core = window.ForumCore;
  if (!core) return;
  const { apiFetch, showToast, flashTip, showConfirmModal, csrfToken, escHTML } = core;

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

    const resetPwdBtn = e.target.closest(".js-reset-user-pwd");
    if (resetPwdBtn) {
      const modalEl = document.getElementById("adminResetPwdModal");
      if (!modalEl) return;
      document.getElementById("resetPwdTargetUserId").value = resetPwdBtn.dataset.userId;
      document.getElementById("resetPwdTargetUsername").textContent = resetPwdBtn.dataset.username || "";
      document.getElementById("resetPwdInput").value = "";
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const presetBtn = e.target.closest(".js-coin-preset");
    if (presetBtn) {
      const input = document.getElementById("coinDeltaInput");
      if (input) input.value = presetBtn.dataset.delta;
      return;
    }

    const openRolesBtn = e.target.closest(".js-open-user-roles");
    if (openRolesBtn) {
      const modalEl = document.getElementById("adminUserRoleModal");
      if (!modalEl) return;
      document.getElementById("roleTargetUserId").value = openRolesBtn.dataset.userId || "";
      document.getElementById("roleTargetUsername").textContent = openRolesBtn.dataset.username || "";
      const activeSet = new Set((openRolesBtn.dataset.roles || "").split(",").map((s) => s.trim()).filter(Boolean));
      modalEl.querySelectorAll(".js-modal-role-chk").forEach((chk) => {
        chk.checked = activeSet.has(chk.value);
      });
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const modBtn = e.target.closest(".js-mod-thread");
    if (modBtn) {
      const action = modBtn.dataset.action;
      const targetSlug = modBtn.dataset.targetSlug || "";
      if (action === "delete") {
        const title = modBtn.dataset.title || `#${modBtn.dataset.id}`;
        const ok = await showConfirmModal({
          title: "确认删除主题",
          message: `确定要删除主题《${title}》吗？若有未结悬赏将自动退还作者，操作将记入审计日志。`,
          confirmText: "确认删除",
          danger: true,
        });
        if (!ok) return;
      } else if (action === "move_board") {
        const ok = await showConfirmModal({
          title: "确认移动版块",
          message: `确定将该主题移至版块「${modBtn.dataset.targetName || targetSlug}」吗？`,
          confirmText: "确认移动",
          danger: false,
        });
        if (!ok) return;
      }
      try {
        await apiFetch(`/api/v1/admin/threads/${modBtn.dataset.id}/moderate`, "POST", {
          action,
          target_board_slug: targetSlug,
        });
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
        moderators: editBoardBtn.dataset.moderators || "",
        postPerm: editBoardBtn.dataset.postPerm || "all",
        minLevel: Number(editBoardBtn.dataset.minLevel || 1),
        minDays: Number(editBoardBtn.dataset.minDays || 0),
        allowReply: editBoardBtn.dataset.allowReply !== "0",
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

    const editAdBtn = e.target.closest(".js-edit-ad");
    if (editAdBtn) {
      const modalEl = document.getElementById("adminAdModal");
      if (!modalEl) return;
      document.getElementById("adFieldId").value = editAdBtn.dataset.id || "0";
      document.getElementById("adFieldSlotKey").value = editAdBtn.dataset.slotKey || "";
      document.getElementById("adFieldSlotLabel").textContent = editAdBtn.dataset.slotKey || "";
      document.getElementById("adFieldTitle").value = editAdBtn.dataset.title || "";
      document.getElementById("adFieldDesc").value = editAdBtn.dataset.desc || "";
      document.getElementById("adFieldUrl").value = editAdBtn.dataset.url || "";
      document.getElementById("adFieldCta").value = editAdBtn.dataset.cta || "";
      document.getElementById("adFieldActive").checked = editAdBtn.dataset.active === "1";
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const toggleAdBtn = e.target.closest(".js-toggle-ad");
    if (toggleAdBtn) {
      const nextActive = toggleAdBtn.dataset.nextActive === "1";
      try {
        await apiFetch("/api/v1/admin/ads", "POST", {
          id: Number(toggleAdBtn.dataset.id),
          slot_key: toggleAdBtn.dataset.slotKey,
          title: toggleAdBtn.dataset.title,
          description: toggleAdBtn.dataset.desc,
          target_url: toggleAdBtn.dataset.url,
          cta_text: toggleAdBtn.dataset.cta,
          is_active: nextActive,
        });
        flashTip(nextActive ? "广告位已启用投放" : "广告位已停用", "success");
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

    const roleSelAllBtn = e.target.closest(".js-role-select-all");
    if (roleSelAllBtn) {
      const group = document.querySelector(`.js-role-perm-group[data-role-id="${roleSelAllBtn.dataset.roleId}"]`);
      if (group) {
        group.querySelectorAll(".js-perm-chk").forEach((c) => { c.checked = true; });
        const cntEl = group.querySelector(".js-role-perm-count");
        if (cntEl) cntEl.textContent = String(group.querySelectorAll(".js-perm-chk:checked").length);
      }
      return;
    }

    const roleClrAllBtn = e.target.closest(".js-role-clear-all");
    if (roleClrAllBtn) {
      const group = document.querySelector(`.js-role-perm-group[data-role-id="${roleClrAllBtn.dataset.roleId}"]`);
      if (group) {
        group.querySelectorAll(".js-perm-chk").forEach((c) => { c.checked = false; });
        const cntEl = group.querySelector(".js-role-perm-count");
        if (cntEl) cntEl.textContent = "0";
      }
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

  document.getElementById("adminUserRoleForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const uid = document.getElementById("roleTargetUserId").value;
    const roleIDs = Array.from(document.querySelectorAll("#roleModalCheckList .js-modal-role-chk:checked")).map((el) => Number(el.value));
    try {
      await apiFetch(`/api/v1/admin/users/${uid}/roles`, "PUT", { role_ids: roleIDs });
      bootstrap.Modal.getInstance(document.getElementById("adminUserRoleModal"))?.hide();
      flashTip("用户管理角色已更新并立即生效", "success");
      window.location.reload();
    } catch {}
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

  document.getElementById("btnGenRandomPwd")?.addEventListener("click", () => {
    const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#";
    const arr = new Uint32Array(12);
    crypto.getRandomValues(arr);
    const pwd = Array.from(arr, (n) => chars[n % chars.length]).join("");
    const input = document.getElementById("resetPwdInput");
    if (input) {
      input.value = pwd;
      navigator.clipboard?.writeText(pwd).catch(() => {});
      showToast("已生成随机密码并复制到剪贴板", "info");
    }
  });

  document.getElementById("adminResetPwdForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const uid = document.getElementById("resetPwdTargetUserId").value;
    const uname = document.getElementById("resetPwdTargetUsername").textContent || `#${uid}`;
    const newPassword = document.getElementById("resetPwdInput").value;
    if (newPassword.length < 6) {
      showToast("新密码长度不能少于 6 位", "warning");
      return;
    }
    try {
      await apiFetch(`/api/v1/admin/users/${uid}/password`, "PUT", { new_password: newPassword });
      bootstrap.Modal.getInstance(document.getElementById("adminResetPwdModal"))?.hide();
      showToast(`已重置用户「${uname}」的登录密码并吊销旧会话`, "success");
    } catch {}
  });

  function syncBoardModalPreview() {
    const icon = document.getElementById("boardFieldIcon")?.value || "bi-chat-square-text";
    const tone = document.getElementById("boardFieldTone")?.value || "node-blue";
    const name = document.getElementById("boardFieldName")?.value.trim() || "新版块名称";
    const desc = document.getElementById("boardFieldDesc")?.value.trim() || "版块简介将实时预览在这里";
    const postPerm = document.getElementById("boardFieldPostPerm")?.value || "all";
    const minLv = Number(document.getElementById("boardFieldMinLevel")?.value || 1);
    const minDays = Number(document.getElementById("boardFieldMinDays")?.value || 0);
    const allowReply = document.getElementById("boardFieldAllowReply")?.checked ?? true;

    const iconBox = document.getElementById("boardModalIconPreview");
    if (iconBox) {
      iconBox.className = `forum-node-icon ${tone} flex-shrink-0`;
      iconBox.innerHTML = `<i class="bi ${icon}"></i>`;
    }
    const nameBox = document.getElementById("boardModalNamePreview");
    if (nameBox) nameBox.textContent = name;
    const descBox = document.getElementById("boardModalDescPreview");
    if (descBox) descBox.textContent = desc;

    const thresholdRow = document.getElementById("boardMemberThresholdRow");
    thresholdRow?.classList.toggle("d-none", postPerm !== "all");

    const ruleBox = document.getElementById("boardModalRulePreview");
    if (ruleBox) {
      let txt = "全员可发";
      let cls = "f-badge f-badge-new flex-shrink-0";
      if (postPerm === "closed") {
        txt = "归档停发";
        cls = "f-badge f-badge-hot flex-shrink-0";
      } else if (postPerm === "staff_only") {
        txt = "仅版务可发帖";
        cls = "f-badge f-badge-bounty flex-shrink-0";
      } else if (minLv > 1 && minDays > 0) {
        txt = `LV.${minLv}+ · 满${minDays}天`;
      } else if (minLv > 1) {
        txt = `LV.${minLv}+ 可发帖`;
      } else if (minDays > 0) {
        txt = `注册满${minDays}天可发帖`;
      }
      if (!allowReply) txt += " · 禁普通回帖";
      ruleBox.className = cls;
      ruleBox.textContent = txt;
    }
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
    const modEl = document.getElementById("boardFieldModerators");
    if (modEl) modEl.value = b.moderators || "";
    const permEl = document.getElementById("boardFieldPostPerm");
    if (permEl) permEl.value = b.postPerm || "all";
    const lvEl = document.getElementById("boardFieldMinLevel");
    if (lvEl) lvEl.value = String(b.minLevel || 1);
    const daysEl = document.getElementById("boardFieldMinDays");
    if (daysEl) daysEl.value = String(b.minDays || 0);
    const replyEl = document.getElementById("boardFieldAllowReply");
    if (replyEl) replyEl.checked = b.allowReply !== false;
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
      postPerm: "all",
      minLevel: 1,
      minDays: 0,
      allowReply: true,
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

  document.getElementById("adminRecycleSearch")?.addEventListener("input", (e) => {
    const kw = e.target.value.trim().toLowerCase();
    document.querySelectorAll("#adminRecycleTbody .js-recycle-row").forEach((row) => {
      const text = (row.dataset.search || "").toLowerCase();
      row.classList.toggle("d-none", Boolean(kw && !text.includes(kw)));
    });
  });

  document.getElementById("adminResolveReportForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const id = document.getElementById("repResolveId").value;
    const action = e.currentTarget.querySelector('input[name="resolve_action"]:checked')?.value || "delete_target";
    const note = document.getElementById("repResolveNote").value.trim();
    try {
      await apiFetch(`/api/v1/admin/reports/${id}/resolve`, "POST", { action, note });
      bootstrap.Modal.getInstance(document.getElementById("adminResolveReportModal"))?.hide();
      flashTip(action === "delete_target" ? "已下架违规内容并通知举报人" : "已驳回结案并通知举报人", "success");
      window.location.reload();
    } catch {}
  });

  document.getElementById("boardFieldName")?.addEventListener("input", syncBoardModalPreview);
  document.getElementById("boardFieldDesc")?.addEventListener("input", syncBoardModalPreview);
  document.getElementById("boardFieldPostPerm")?.addEventListener("change", syncBoardModalPreview);
  document.getElementById("boardFieldMinLevel")?.addEventListener("change", syncBoardModalPreview);
  document.getElementById("boardFieldMinDays")?.addEventListener("input", syncBoardModalPreview);
  document.getElementById("boardFieldAllowReply")?.addEventListener("change", syncBoardModalPreview);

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
        post_perm: document.getElementById("boardFieldPostPerm")?.value || "all",
        min_post_level: Number(document.getElementById("boardFieldMinLevel")?.value || 1),
        min_post_days: Number(document.getElementById("boardFieldMinDays")?.value || 0),
        allow_reply: document.getElementById("boardFieldAllowReply")?.checked ?? true,
        moderators: document.getElementById("boardFieldModerators")?.value.trim() ?? "",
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


  document.addEventListener("click", async (e) => {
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
      const ok = await showConfirmModal({
        title: "删除发帖模板",
        message: `确定删除发帖模板「${delTplBtn.dataset.name || ""}」吗？`,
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

    // Admin open resolve report modal
    const openRepModalBtn = e.target.closest(".js-open-resolve-report");
    if (openRepModalBtn) {
      const modalEl = document.getElementById("adminResolveReportModal");
      if (!modalEl) return;
      document.getElementById("repResolveId").value = openRepModalBtn.dataset.id || "";
      document.getElementById("repResolveSummary").textContent = openRepModalBtn.dataset.summary || "";
      document.getElementById("repResolveReason").textContent = openRepModalBtn.dataset.reason || "";
      document.getElementById("repResolveNote").value = "";
      const defaultRadio = modalEl.querySelector('input[name="resolve_action"][value="delete_target"]');
      if (defaultRadio) defaultRadio.checked = true;
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const repNotePreset = e.target.closest(".js-rep-note-preset");
    if (repNotePreset) {
      const input = document.getElementById("repResolveNote");
      if (input) input.value = repNotePreset.dataset.note || "";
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

    const openLinkBtn = e.target.closest(".js-open-link-modal");
    if (openLinkBtn) {
      const modalEl = document.getElementById("adminLinkModal");
      if (!modalEl) return;
      const id = Number(openLinkBtn.dataset.id || 0);
      document.getElementById("adminLinkModalTitle").innerHTML = `<i class="bi bi-link-45deg text-primary me-1"></i>${id > 0 ? "编辑友情链接" : "新增友情链接"}`;
      document.getElementById("linkFieldId").value = String(id);
      document.getElementById("linkFieldName").value = openLinkBtn.dataset.name || "";
      document.getElementById("linkFieldUrl").value = openLinkBtn.dataset.url || "";
      document.getElementById("linkFieldDesc").value = openLinkBtn.dataset.desc || "";
      document.getElementById("linkFieldSort").value = openLinkBtn.dataset.sort || "100";
      document.getElementById("linkFieldActive").checked = id > 0 ? openLinkBtn.dataset.active === "1" : true;
      bootstrap.Modal.getOrCreateInstance(modalEl).show();
      return;
    }

    const sysLinkPreset = e.target.closest(".js-sysmsg-link-preset");
    if (sysLinkPreset) {
      const linkInput = document.getElementById("sysMsgLink");
      if (linkInput) linkInput.value = sysLinkPreset.dataset.link || "";
      return;
    }

    const annFilterBtn = e.target.closest(".js-ann-filter");
    if (annFilterBtn) {
      const filter = annFilterBtn.dataset.filter || "all";
      document.querySelectorAll("#adminAnnFilterTabs .js-ann-filter").forEach((b) => b.classList.toggle("active", b === annFilterBtn));
      document.querySelectorAll("#adminAnnTbody .js-ann-row").forEach((row) => {
        row.classList.toggle("d-none", filter !== "all" && row.dataset.state !== filter);
      });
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
      const maxBrandKB = Number(document.body.dataset.maxBrandKb || 1024);
      if (file.size > maxBrandKB * 1024) {
        showToast(`图标文件不能超过 ${maxBrandKB}KB`, "warning");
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
      if (hidden) {
        hidden.value = pal;
        hidden.dispatchEvent(new Event("change", { bubbles: true }));
      }
      document.documentElement.setAttribute("data-palette", pal);
      document.querySelectorAll("#adminPalettePicker .js-pick-palette").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
    });
  });

  // Admin Site Settings: segmented tabs, quick filter search, live member card preview & dirty state bar
  (() => {
    const form = document.getElementById("adminSiteSettingsForm");
    if (!form) return;

    const TAB_STORAGE_KEY = "kubbs_admin_settings_tab";
    const tabs = Array.from(form.querySelectorAll("#adminSettingsTabs .admin-settings-tab"));
    const panes = Array.from(form.querySelectorAll(".admin-settings-pane"));
    const searchInput = document.getElementById("adminSettingsSearch");
    const searchBanner = document.getElementById("adminSettingsSearchBanner");
    const searchKwEl = document.getElementById("adminSettingsSearchKw");
    const searchCountEl = document.getElementById("adminSettingsSearchCount");
    const saveBar = form.querySelector(".admin-settings-savebar");
    const dirtyStatus = document.getElementById("adminSettingsDirtyStatus");
    const resetBtn = document.getElementById("btnResetSiteSettings");

    let activeTab = sessionStorage.getItem(TAB_STORAGE_KEY) || "basic";
    if (window.location.hash.startsWith("#tab-")) {
      activeTab = window.location.hash.slice(5);
    }
    if (!panes.some((p) => p.dataset.pane === activeTab)) {
      activeTab = "basic";
    }

    function switchTab(tabName) {
      activeTab = tabName;
      sessionStorage.setItem(TAB_STORAGE_KEY, tabName);
      if (history.replaceState) {
        history.replaceState(null, "", `#tab-${tabName}`);
      }
      tabs.forEach((btn) => {
        const isCurrent = btn.dataset.tab === tabName;
        btn.classList.toggle("active", isCurrent);
        btn.setAttribute("aria-selected", isCurrent ? "true" : "false");
      });
      panes.forEach((pane) => {
        pane.classList.toggle("d-none", pane.dataset.pane !== tabName);
        pane.querySelectorAll(".js-setting-item").forEach((item) => item.classList.remove("d-none"));
      });
    }

    tabs.forEach((btn) => {
      btn.addEventListener("click", () => {
        if (searchInput && searchInput.value) {
          searchInput.value = "";
          searchBanner?.classList.add("d-none");
        }
        switchTab(btn.dataset.tab);
      });
    });

    switchTab(activeTab);

    // Instant cross-tab setting filter
    function applySettingsFilter() {
      const kw = (searchInput?.value || "").trim().toLowerCase();
      if (!kw) {
        searchBanner?.classList.add("d-none");
        switchTab(activeTab);
        return;
      }
      let matchedTotal = 0;
      panes.forEach((pane) => {
        let paneMatches = 0;
        pane.querySelectorAll(".js-setting-item").forEach((item) => {
          const hay = `${item.dataset.keywords || ""} ${item.textContent || ""}`.toLowerCase();
          const hit = hay.includes(kw);
          item.classList.toggle("d-none", !hit);
          if (hit) paneMatches++;
        });
        matchedTotal += paneMatches;
        pane.classList.toggle("d-none", paneMatches === 0);
      });
      if (searchKwEl) searchKwEl.textContent = searchInput.value.trim();
      if (searchCountEl) searchCountEl.textContent = String(matchedTotal);
      searchBanner?.classList.remove("d-none");
    }

    searchInput?.addEventListener("input", applySettingsFilter);
    document.getElementById("btnClearSettingsSearch")?.addEventListener("click", () => {
      if (searchInput) searchInput.value = "";
      applySettingsFilter();
    });

    // Live preview for New Member Onboarding tab
    const syncMemberPreview = () => {
      const role = document.getElementById("cfgDefaultRole")?.value.trim() || "注册会员";
      const coins = document.getElementById("cfgRegisterCoins")?.value || "0";
      const rep = document.getElementById("cfgRegisterRep")?.value || "0";
      const bio = document.getElementById("cfgDefaultBio")?.value.trim();
      const sig = document.getElementById("cfgDefaultSig")?.value.trim();
      const elRole = document.getElementById("previewDefaultRole");
      const elCoins = document.getElementById("previewRegCoins");
      const elRep = document.getElementById("previewRegRep");
      const elBio = document.getElementById("previewDefaultBio");
      const elSig = document.getElementById("previewDefaultSig");
      if (elRole) elRole.textContent = role;
      if (elCoins) elCoins.textContent = coins;
      if (elRep) elRep.textContent = rep;
      if (elBio) elBio.textContent = bio || "（未设置默认简介）";
      if (elSig) elSig.textContent = sig ? `—— ${sig}` : "（无默认帖尾签名）";
    };
    ["cfgDefaultRole", "cfgRegisterCoins", "cfgRegisterRep", "cfgDefaultBio", "cfgDefaultSig"].forEach((id) => {
      document.getElementById(id)?.addEventListener("input", syncMemberPreview);
    });

    // Dirty state tracking & Ctrl/Cmd+S shortcut
    const snapshot = () => new URLSearchParams(new FormData(form)).toString();
    const initialSnap = snapshot();
    const initialPalette = document.getElementById("cfgThemePalette")?.value || "warm-teal";

    function syncDirtyState() {
      const isDirty = snapshot() !== initialSnap;
      saveBar?.classList.toggle("is-dirty", isDirty);
      resetBtn?.classList.toggle("d-none", !isDirty);
      if (dirtyStatus) {
        dirtyStatus.innerHTML = isDirty
          ? `<span class="fw-medium"><span class="admin-dirty-dot"></span>检测到未保存的配置变更，点击右侧「保存站点设置」立即全站生效</span>`
          : `<span class="text-muted"><i class="bi bi-check2-circle text-success me-1"></i>全部 4 个分组配置将一次性保存并自动刷新 Redis 缓存（支持 Ctrl/⌘+S）</span>`;
      }
    }

    form.addEventListener("input", syncDirtyState);
    form.addEventListener("change", syncDirtyState);
    document.querySelectorAll("#siteIconPicker .js-pick-site-icon, #btnResetSiteFavicon").forEach((el) => {
      el.addEventListener("click", () => setTimeout(syncDirtyState, 0));
    });

    resetBtn?.addEventListener("click", () => {
      form.reset();
      document.documentElement.setAttribute("data-palette", initialPalette);
      document.querySelectorAll("#adminPalettePicker .js-pick-palette").forEach((b) => {
        b.classList.toggle("active", b.dataset.palette === initialPalette);
      });
      syncMemberPreview();
      syncDirtyState();
      showToast("已恢复为上次保存的配置", "info");
    });

    document.addEventListener("keydown", (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        form.requestSubmit();
      }
    });
  })();

  // Admin save site settings
  document.getElementById("adminSiteSettingsForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    if (!form.checkValidity()) {
      const invalidEl = form.querySelector(":invalid");
      if (invalidEl) {
        const pane = invalidEl.closest(".admin-settings-pane");
        if (pane) {
          form.querySelector(`#adminSettingsTabs .admin-settings-tab[data-tab="${pane.dataset.pane}"]`)?.click();
        }
        invalidEl.focus();
        invalidEl.reportValidity?.();
      }
      return;
    }
    const fd = new FormData(form);
    try {
      await apiFetch("/api/v1/admin/settings", "POST", {
        site_name: String(fd.get("site_name") || "").trim(),
        site_description: String(fd.get("site_description") || "").trim(),
        site_keywords: String(fd.get("site_keywords") || "").trim(),
        site_since: String(fd.get("site_since") || "").trim(),
        site_announcement: String(fd.get("site_announcement") || "").trim(),
        register_coins: Number(fd.get("register_coins") ?? 80),
        register_reputation: Number(fd.get("register_reputation") ?? 5),
        default_role_title: String(fd.get("default_role_title") || "注册会员").trim(),
        default_user_bio: String(fd.get("default_user_bio") ?? "").trim(),
        default_user_signature: String(fd.get("default_user_signature") ?? "").trim(),
        post_coins: Number(fd.get("post_coins") ?? 10),
        reply_coins: Number(fd.get("reply_coins") ?? 2),
        checkin_coins: Number(fd.get("checkin_coins") ?? 5),
        streak_7_bonus: Number(fd.get("streak_7_bonus") ?? 20),
        avatar_upload_coins: Number(fd.get("avatar_upload_coins") ?? 0),
        cover_upload_coins: Number(fd.get("cover_upload_coins") ?? 0),
        daily_rep_cap: Number(fd.get("daily_rep_cap") || 50),
        post_rep: Number(fd.get("post_rep") ?? 3),
        reply_rep: Number(fd.get("reply_rep") ?? 1),
        like_rep: Number(fd.get("like_rep") ?? 2),
        checkin_rep: Number(fd.get("checkin_rep") ?? 1),
        digest_rep: Number(fd.get("digest_rep") ?? 20),
        accept_answer_coins: Number(fd.get("accept_answer_coins") ?? 10),
        accept_answer_rep: Number(fd.get("accept_answer_rep") ?? 10),
        bounty_accept_rep: Number(fd.get("bounty_accept_rep") ?? 15),
        hot_replies_threshold: Number(fd.get("hot_replies_threshold") || 10),
        hot_views_threshold: Number(fd.get("hot_views_threshold") || 100),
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

  // Admin save security, captcha studio & sensitive words settings (segmented tabs + search + dirty bar)
  (() => {
    const form = document.getElementById("adminSecurityForm");
    if (!form) return;

    const TAB_STORAGE_KEY = "kubbs_admin_security_tab";
    const tabs = Array.from(form.querySelectorAll("#adminSecurityTabs .admin-settings-tab"));
    const panes = Array.from(form.querySelectorAll(".admin-settings-pane"));
    const searchInput = document.getElementById("adminSecuritySearch");
    const searchBanner = document.getElementById("adminSecuritySearchBanner");
    const searchKwEl = document.getElementById("adminSecuritySearchKw");
    const searchCountEl = document.getElementById("adminSecuritySearchCount");
    const saveBar = form.querySelector(".admin-settings-savebar");
    const dirtyStatus = document.getElementById("adminSecurityDirtyStatus");
    const resetBtn = document.getElementById("btnResetSecuritySettings");

    const allowReg = document.getElementById("cfgAllowRegister");
    const reqInvite = document.getElementById("cfgRequireInvite");
    const inviteBox = document.getElementById("inviteRuleBox");
    const wordsTa = document.getElementById("cfgSensitiveWords");
    const wordCntEl = document.getElementById("sensitiveWordCount");
    const sandboxInput = document.getElementById("sensitiveSandboxInput");
    const sandboxResult = document.getElementById("sensitiveSandboxResult");

    const paletteSel = document.getElementById("cfgCaptchaPalette");
    const lenSel = document.getElementById("cfgCaptchaLength");
    const speedInput = document.getElementById("cfgCaptchaSpeed");
    const speedValEl = document.getElementById("captchaSpeedVal");
    const mainImg = document.getElementById("previewMainImg");
    const testInput = document.getElementById("previewTestInput");
    const hintEl = document.getElementById("previewAnswerHint");
    const freezeBtn = document.getElementById("btnPreviewFreeze");

    let freezeSingleFrame = false;
    let lastPreviewBundle = null;
    let previewTimer = null;

    // 1. Tab 切换与跨分组筛选
    let activeTab = sessionStorage.getItem(TAB_STORAGE_KEY) || "access";
    if (window.location.hash.startsWith("#tab-")) {
      activeTab = window.location.hash.slice(5);
    }
    if (!panes.some((p) => p.dataset.pane === activeTab)) {
      activeTab = "access";
    }

    function switchTab(tabName) {
      activeTab = tabName;
      sessionStorage.setItem(TAB_STORAGE_KEY, tabName);
      if (history.replaceState) {
        history.replaceState(null, "", `#tab-${tabName}`);
      }
      tabs.forEach((btn) => {
        const isCurrent = btn.dataset.tab === tabName;
        btn.classList.toggle("active", isCurrent);
        btn.setAttribute("aria-selected", isCurrent ? "true" : "false");
      });
      panes.forEach((pane) => {
        pane.classList.toggle("d-none", pane.dataset.pane !== tabName);
        pane.querySelectorAll(".js-setting-item").forEach((item) => item.classList.remove("d-none"));
      });
    }

    tabs.forEach((btn) => {
      btn.addEventListener("click", () => {
        if (searchInput && searchInput.value) {
          searchInput.value = "";
          searchBanner?.classList.add("d-none");
        }
        switchTab(btn.dataset.tab);
      });
    });

    switchTab(activeTab);

    function applySecurityFilter() {
      const kw = (searchInput?.value || "").trim().toLowerCase();
      if (!kw) {
        searchBanner?.classList.add("d-none");
        switchTab(activeTab);
        return;
      }
      let matchedTotal = 0;
      panes.forEach((pane) => {
        let paneMatches = 0;
        pane.querySelectorAll(".js-setting-item").forEach((item) => {
          const hay = `${item.dataset.keywords || ""} ${item.textContent || ""}`.toLowerCase();
          const hit = hay.includes(kw);
          item.classList.toggle("d-none", !hit);
          if (hit) paneMatches++;
        });
        matchedTotal += paneMatches;
        pane.classList.toggle("d-none", paneMatches === 0);
      });
      if (searchKwEl) searchKwEl.textContent = searchInput.value.trim();
      if (searchCountEl) searchCountEl.textContent = String(matchedTotal);
      searchBanner?.classList.remove("d-none");
    }

    searchInput?.addEventListener("input", applySecurityFilter);
    document.getElementById("btnClearSecuritySearch")?.addEventListener("click", () => {
      if (searchInput) searchInput.value = "";
      applySecurityFilter();
    });

    // 2. 表单值读写辅助与准入状态预览
    const getRadioVal = (name, fallback) => {
      const checked = form.querySelector(`input[name="${name}"]:checked`);
      return checked ? checked.value : fallback;
    };

    const setRadioVal = (name, val) => {
      form.querySelectorAll(`input[name="${name}"]`).forEach((inp) => {
        inp.checked = String(inp.value) === String(val);
        const card = inp.closest(".admin-captcha-choice, .admin-noise-tier");
        card?.classList.toggle("is-active", inp.checked);
      });
    };

    const parseWords = (raw) => {
      const seen = new Set();
      const out = [];
      String(raw || "").split(/[\n,，;；]+/).forEach((part) => {
        const w = part.trim();
        if (!w) return;
        const key = w.toLowerCase();
        if (seen.has(key)) return;
        seen.add(key);
        out.push(w);
      });
      return out;
    };

    const syncAccessPreview = () => {
      const badge = document.getElementById("accessPreviewBadge");
      const title = document.getElementById("accessPreviewTitle");
      const desc = document.getElementById("accessPreviewDesc");
      const open = allowReg ? allowReg.checked : true;
      const invite = reqInvite ? reqInvite.checked : false;

      if (!open) {
        if (badge) {
          badge.className = "badge rounded-pill bg-danger-subtle text-danger border border-danger-subtle";
          badge.textContent = "已暂停注册";
        }
        if (title) title.textContent = "封闭维护 / 暂停纳新模式";
        if (desc) desc.textContent = "前台注册按钮已禁用并展示维护提示，仅允许存量会员登录访问社区。";
      } else if (invite) {
        if (badge) {
          badge.className = "badge rounded-pill bg-warning-subtle text-warning-emphasis border border-warning-subtle";
          badge.textContent = "仅限受邀注册";
        }
        if (title) title.textContent = "邀请码准入模式";
        if (desc) desc.textContent = "新用户必须持有有效单次邀请码并完成验证码校验方可加入，适合高纯粹度圈层防刷。";
      } else {
        if (badge) {
          badge.className = "badge rounded-pill bg-success-subtle text-success border border-success-subtle";
          badge.textContent = "开放注册中";
        }
        if (title) title.textContent = "公开自助注册模式";
        if (desc) desc.textContent = "新访客通过人机验证码校验后即可直接创建账号，并自动发放初始铜币与默认头衔。";
      }
    };

    // 3. 敏感词实时自测沙盒
    const escRegExp = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const syncSensitiveSandbox = () => {
      if (!sandboxInput || !sandboxResult) return;
      const sample = sandboxInput.value;
      if (!sample.trim()) {
        sandboxResult.className = "p-3 rounded border small text-muted";
        sandboxResult.textContent = "输入测试文本后将在此实时显示放行、拦截或星号脱敏结果。";
        return;
      }
      const words = parseWords(wordsTa?.value || "");
      const mode = getRadioVal("sensitive_mode", "block");
      if (words.length === 0) {
        sandboxResult.className = "p-3 rounded border small text-success";
        sandboxResult.innerHTML = `<i class="bi bi-check-circle me-1"></i><strong>正常放行</strong>（当前敏感词库为空）`;
        return;
      }
      const hits = [];
      let masked = sample;
      words.forEach((w) => {
        const re = new RegExp(escRegExp(w), "gi");
        if (re.test(sample)) {
          hits.push(w);
          masked = masked.replace(re, "*".repeat(Array.from(w).length));
        }
      });
      if (hits.length === 0) {
        sandboxResult.className = "p-3 rounded border small text-success";
        sandboxResult.innerHTML = `<i class="bi bi-check-circle me-1"></i><strong>正常放行</strong> · 未命中任何敏感词`;
      } else if (mode === "mask") {
        sandboxResult.className = "p-3 rounded border small text-warning-emphasis";
        sandboxResult.innerHTML = `<div class="fw-semibold mb-1"><i class="bi bi-shield-exclamation me-1"></i>命中 ${hits.length} 个词条（脱敏放行）：</div><div class="font-monospace p-2 rounded border bg-body">${escHTML(masked)}</div>`;
      } else {
        sandboxResult.className = "p-3 rounded border small text-danger";
        sandboxResult.innerHTML = `<i class="bi bi-slash-circle me-1"></i><strong>直接拦截拒绝入库</strong> · 命中词条：<code>${escHTML(hits.join("、"))}</code>`;
      }
    };

    // 4. 验证码天平指标与 Go 后端实时真图预览
    const syncCaptchaMetrics = () => {
      const style = getRadioVal("captcha_style", "scan_anim");
      const type = getRadioVal("captcha_type", "alphanum");
      const noiseLv = Number(getRadioVal("captcha_noise_level", "2"));
      const charLen = Number(lenSel?.value || 4);

      let sec = 38 + noiseLv * 13;
      if (style === "scan_anim") sec += 16;
      if (style === "blink_anim") sec += 20;
      if (style === "wave_anim") sec += 13;
      if (type === "mixed") sec += 5;
      if (charLen === 5 && type !== "math") sec += 4;
      sec = Math.min(98, sec);

      let ease = 104 - noiseLv * 11;
      if (noiseLv === 4) ease -= 12;
      if (style === "blink_anim") ease -= 4;
      if (type === "math") ease += 3;
      ease = Math.max(58, Math.min(98, ease));
      const estSec = (1.1 + (100 - ease) * 0.045).toFixed(1);

      const secScoreEl = document.getElementById("captchaSecScore");
      const secBar = document.getElementById("captchaSecBar");
      const easeScoreEl = document.getElementById("captchaEaseScore");
      const easeBar = document.getElementById("captchaEaseBar");
      const lv4Warn = document.getElementById("captchaLv4Warn");

      if (secScoreEl) secScoreEl.textContent = `${sec} / 100`;
      if (secBar) {
        secBar.style.width = `${sec}%`;
        secBar.style.backgroundColor = sec >= 80 ? "var(--f-brand)" : "#d97706";
      }
      if (easeScoreEl) easeScoreEl.textContent = `${ease}% (~${estSec}s)`;
      if (easeBar) {
        easeBar.style.width = `${ease}%`;
        easeBar.style.backgroundColor = ease >= 80 ? "#16a34a" : (ease >= 70 ? "#d97706" : "#dc2626");
      }
      lv4Warn?.classList.toggle("d-none", noiseLv !== 4);

      document.querySelectorAll("#adminCaptchaMatrix .admin-matrix-tile").forEach((tile) => {
        tile.classList.toggle("is-selected", tile.dataset.style === style);
      });
    };

    const applyPreviewBundle = (bundle) => {
      if (!bundle || !bundle.images) return;
      lastPreviewBundle = bundle;
      const curStyle = getRadioVal("captcha_style", "scan_anim");
      if (mainImg && bundle.images[curStyle]) {
        mainImg.src = bundle.images[curStyle];
      }
      document.querySelectorAll("#adminCaptchaMatrix img[data-matrix-img]").forEach((img) => {
        const st = img.dataset.matrixImg;
        if (bundle.images[st]) img.src = bundle.images[st];
      });
      const promptEl = document.getElementById("previewPromptLabel");
      if (promptEl) {
        promptEl.textContent = bundle.actual_type === "math"
          ? "前台实际渲染效果（当前题型：算术口算 · 点击图片换一题）："
          : "前台实际渲染效果（当前题型：去混淆字符 · 点击图片换一题）：";
      }
    };

    const fetchCaptchaPreview = async () => {
      const params = new URLSearchParams({
        type: getRadioVal("captcha_type", "alphanum"),
        style: getRadioVal("captcha_style", "scan_anim"),
        noise_level: getRadioVal("captcha_noise_level", "2"),
        palette: paletteSel?.value || "adaptive",
        length: lenSel?.value || "4",
        speed: speedInput?.value || "1.0",
        theme: document.documentElement.getAttribute("data-bs-theme") || "light",
        freeze: freezeSingleFrame ? "1" : "0",
      });
      try {
        const resp = await fetch(`/api/v1/admin/captcha/preview?${params.toString()}`);
        const json = await resp.json();
        if (resp.ok && json.code === 0 && json.data) {
          applyPreviewBundle(json.data);
          if (testInput) testInput.value = "";
          if (hintEl) {
            hintEl.className = "small text-muted";
            hintEl.textContent = freezeSingleFrame
              ? "已定格单帧 PNG，可观察动态遮罩/拆帧在静态截图下的防护效果"
              : "可直接在上方输入框回车自测辨识度";
          }
        }
      } catch {}
    };

    const schedulePreview = (delayMs = 80) => {
      clearTimeout(previewTimer);
      previewTimer = setTimeout(fetchCaptchaPreview, delayMs);
    };

    const syncSecurityUI = () => {
      if (inviteBox && allowReg) {
        inviteBox.style.opacity = allowReg.checked ? "1" : "0.55";
      }
      if (wordCntEl && wordsTa) {
        wordCntEl.textContent = String(parseWords(wordsTa.value).length);
      }
      if (speedValEl && speedInput) {
        speedValEl.textContent = `${Number(speedInput.value).toFixed(1)}x`;
      }
      syncAccessPreview();
      syncCaptchaMetrics();
      syncSensitiveSandbox();
    };

    // 5. Dirty 状态检测、放弃修改与 Ctrl/Cmd+S 快捷键
    const snapshot = () => new URLSearchParams(new FormData(form)).toString();
    const initialSnap = snapshot();

    const syncDirtyState = () => {
      const isDirty = snapshot() !== initialSnap;
      saveBar?.classList.toggle("is-dirty", isDirty);
      resetBtn?.classList.toggle("d-none", !isDirty);
      if (dirtyStatus) {
        dirtyStatus.innerHTML = isDirty
          ? `<span class="fw-medium"><span class="admin-dirty-dot"></span>检测到未保存的安全配置变更，点击右侧「保存安全设置」立即生效</span>`
          : `<span class="text-muted"><i class="bi bi-check2-circle text-success me-1"></i>全部 3 个安全分组配置将一次性保存并即时热生效（支持 Ctrl/⌘+S）</span>`;
      }
    };

    form.addEventListener("input", syncDirtyState);
    form.addEventListener("change", syncDirtyState);

    resetBtn?.addEventListener("click", () => {
      form.reset();
      ["captcha_trigger", "captcha_type", "captcha_style", "captcha_noise_level"].forEach((name) => {
        setRadioVal(name, getRadioVal(name, ""));
      });
      syncSecurityUI();
      syncDirtyState();
      schedulePreview(30);
      showToast("已恢复为上次保存的安全配置", "info");
    });

    document.addEventListener("keydown", (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        form.requestSubmit();
      }
    });

    // 6. 交互事件绑定
    form.querySelectorAll("[data-captcha-group] input[type='radio']").forEach((inp) => {
      inp.addEventListener("change", () => {
        setRadioVal(inp.name, inp.value);
        syncCaptchaMetrics();
        syncDirtyState();
        if (inp.name === "captcha_style" && lastPreviewBundle && !freezeSingleFrame) {
          applyPreviewBundle(lastPreviewBundle);
        } else if (inp.name !== "captcha_trigger") {
          schedulePreview(40);
        }
      });
    });

    document.getElementById("adminCaptchaMatrix")?.addEventListener("click", (e) => {
      const tile = e.target.closest(".admin-matrix-tile");
      if (!tile) return;
      setRadioVal("captcha_style", tile.dataset.style);
      syncCaptchaMetrics();
      syncDirtyState();
      if (lastPreviewBundle && !freezeSingleFrame) {
        applyPreviewBundle(lastPreviewBundle);
      } else {
        schedulePreview(30);
      }
    });

    const PRESETS = {
      daily: { trigger: "smart", type: "math", style: "static", noise: 2, len: "4", speed: "1.0" },
      anti_ocr: { trigger: "smart", type: "alphanum", style: "scan_anim", noise: 2, len: "4", speed: "1.0" },
      under_attack: { trigger: "always", type: "mixed", style: "blink_anim", noise: 3, len: "5", speed: "1.2" },
    };

    form.querySelectorAll(".js-captcha-preset").forEach((btn) => {
      btn.addEventListener("click", () => {
        const p = PRESETS[btn.dataset.preset];
        if (!p) return;
        setRadioVal("captcha_trigger", p.trigger);
        setRadioVal("captcha_type", p.type);
        setRadioVal("captcha_style", p.style);
        setRadioVal("captcha_noise_level", p.noise);
        if (lenSel) lenSel.value = p.len;
        if (speedInput) speedInput.value = p.speed;
        syncSecurityUI();
        syncDirtyState();
        schedulePreview(30);
        showToast("已套用场景预设，点击底部「保存安全设置」后全站生效", "info");
      });
    });

    paletteSel?.addEventListener("change", () => schedulePreview(30));
    lenSel?.addEventListener("change", () => {
      syncSecurityUI();
      schedulePreview(30);
    });
    speedInput?.addEventListener("input", () => {
      syncSecurityUI();
      schedulePreview(140);
    });

    document.getElementById("btnPreviewReroll")?.addEventListener("click", () => fetchCaptchaPreview());
    mainImg?.addEventListener("click", () => fetchCaptchaPreview());

    freezeBtn?.addEventListener("click", () => {
      freezeSingleFrame = !freezeSingleFrame;
      freezeBtn.classList.toggle("forum-btn-primary", freezeSingleFrame);
      freezeBtn.classList.toggle("forum-btn-ghost", !freezeSingleFrame);
      freezeBtn.innerHTML = freezeSingleFrame
        ? '<i class="bi bi-play-fill me-1"></i>恢复动态图'
        : '<i class="bi bi-camera me-1"></i>模拟单帧截图';
      fetchCaptchaPreview();
    });

    const checkPreviewAnswer = () => {
      if (!lastPreviewBundle || !testInput || !hintEl) return;
      const v = testInput.value.trim();
      if (!v) {
        hintEl.className = "small text-danger";
        hintEl.textContent = "请先在上方输入你看到的答案";
        return;
      }
      if (v.toUpperCase() === String(lastPreviewBundle.answer || "").toUpperCase()) {
        hintEl.className = "small text-success fw-semibold";
        hintEl.textContent = `✓ 识别准确（正确答案：${lastPreviewBundle.answer}）`;
      } else {
        hintEl.className = "small text-danger fw-semibold";
        hintEl.textContent = `✕ 输入为「${v}」，实际答案为「${lastPreviewBundle.answer}」`;
      }
    };

    document.getElementById("btnCheckPreviewAns")?.addEventListener("click", checkPreviewAnswer);
    testInput?.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        checkPreviewAnswer();
      }
    });

    document.querySelectorAll(".js-theme-toggle").forEach((btn) => {
      btn.addEventListener("click", () => setTimeout(fetchCaptchaPreview, 80));
    });

    allowReg?.addEventListener("change", syncSecurityUI);
    reqInvite?.addEventListener("change", syncSecurityUI);
    wordsTa?.addEventListener("input", syncSecurityUI);
    sandboxInput?.addEventListener("input", syncSensitiveSandbox);
    form.querySelectorAll("input[name='sensitive_mode']").forEach((r) => {
      r.addEventListener("change", syncSensitiveSandbox);
    });

    document.getElementById("btnNormalizeSensitiveWords")?.addEventListener("click", () => {
      if (!wordsTa) return;
      const list = parseWords(wordsTa.value);
      wordsTa.value = list.join("\n");
      syncSecurityUI();
      syncDirtyState();
      showToast(`已完成去重整理，当前保留 ${list.length} 个独立词条`, "info");
    });

    syncSecurityUI();
    fetchCaptchaPreview();

    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      const fd = new FormData(form);
      try {
        await apiFetch("/api/v1/admin/security", "POST", {
          allow_register: allowReg?.checked || false,
          require_invite_code: reqInvite?.checked || false,
          sensitive_mode: String(fd.get("sensitive_mode") || "block"),
          sensitive_words: parseWords(wordsTa?.value || "").join("\n"),
          captcha_trigger: getRadioVal("captcha_trigger", "smart"),
          captcha_type: getRadioVal("captcha_type", "alphanum"),
          captcha_style: getRadioVal("captcha_style", "scan_anim"),
          captcha_noise_level: Number(getRadioVal("captcha_noise_level", "2")),
          captcha_palette: paletteSel?.value || "adaptive",
          captcha_length: Number(lenSel?.value || 4),
          captcha_speed: Number(speedInput?.value || 1.0),
        });
        flashTip("安全风控与人机验证码设置已保存并实时生效", "success");
        window.location.reload();
      } catch {}
    });
  })();

  // Live permission counter on RBAC matrix
  document.addEventListener("change", (e) => {
    const chk = e.target?.closest?.(".js-perm-chk");
    if (!chk) return;
    const group = chk.closest(".js-role-perm-group");
    const cntEl = group?.querySelector(".js-role-perm-count");
    if (cntEl && group) {
      cntEl.textContent = String(group.querySelectorAll(".js-perm-chk:checked").length);
    }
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


  document.getElementById("adminAdForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await apiFetch("/api/v1/admin/ads", "POST", {
        id: Number(document.getElementById("adFieldId").value || 0),
        slot_key: document.getElementById("adFieldSlotKey").value.trim(),
        title: document.getElementById("adFieldTitle").value.trim(),
        description: document.getElementById("adFieldDesc").value.trim(),
        target_url: document.getElementById("adFieldUrl").value.trim(),
        cta_text: document.getElementById("adFieldCta").value.trim(),
        is_active: document.getElementById("adFieldActive").checked,
      });
      bootstrap.Modal.getInstance(document.getElementById("adminAdModal"))?.hide();
      flashTip("广告位配置已保存并立即生效", "success");
      window.location.reload();
    } catch {}
  });

  document.getElementById("adminLinkForm")?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const id = Number(document.getElementById("linkFieldId").value || 0);
    try {
      await apiFetch("/api/v1/admin/links", "POST", {
        id,
        name: document.getElementById("linkFieldName").value.trim(),
        url: document.getElementById("linkFieldUrl").value.trim(),
        description: document.getElementById("linkFieldDesc").value.trim(),
        sort_order: Number(document.getElementById("linkFieldSort").value || 100),
        is_active: document.getElementById("linkFieldActive").checked,
      });
      bootstrap.Modal.getInstance(document.getElementById("adminLinkModal"))?.hide();
      flashTip(id > 0 ? "友情链接已更新" : "友情链接已新增", "success");
      window.location.reload();
    } catch {}
  });
})();
