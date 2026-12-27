package admin

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"net/http"
	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/fabao"
	"tw_wind/lib/storage"
)

func (s *Server) handleCatalogEquipmentMeta(w http.ResponseWriter, r *http.Request) {
	templateID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	meta, err := GetEquipmentMeta(templateID)
	if err != nil {
		WriteError(w, http.StatusNotFound, "equipment_not_found", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, meta)
}

func (s *Server) handleCatalogFeathers(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, GetFeatherCatalogMeta())
}

func (s *Server) handleCatalogFabaos(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, GetFabaoCatalogMeta())
}

func (s *Server) handleCatalogGems(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, GetGemCatalogMeta())
}

func selectPlayerInventory(p *app.Player, container string) (*app.Inventory, int16, error) {
	switch strings.ToLower(strings.TrimSpace(container)) {
	case "bag":
		if p.Bag == nil {
			p.Bag = app.NewInventory("随身背包", app.DefaultBagCapacity)
		}
		return p.Bag, app.DefaultBagCapacity, nil
	case "material":
		inv := p.EnsureMaterialBag()
		return inv, app.DefaultMaterialCapacity, nil
	case "storage":
		inv := p.EnsureStorage()
		return inv, app.DefaultStorageCapacity, nil
	case "equipment":
		if p.Equipment == nil {
			p.Equipment = app.NewInventory("已穿装备", 16)
		}
		return p.Equipment, 16, nil
	default:
		return nil, 0, errors.New("目标容器仅支持 bag、material、storage 或 equipment")
	}
}

func cloneItemForEdit(src *app.Item) (*app.Item, error) {
	if src == nil {
		return nil, errors.New("物品实例为空")
	}
	return app.CloneItem(src, 0, 0), nil
}

func grantItemsToInventory(inv *app.Inventory, defaultCap int16, container, category string, templateID, count int32, bind bool, equipSpec *EquipCustomSpec, featherSpec *FeatherCustomSpec, fabaoSpec *FabaoCustomSpec) (string, error) {
	if inv == nil {
		return "", errors.New("目标容器尚未初始化")
	}
	if inv.Slots == nil {
		inv.Slots = make(map[int16]*app.Item)
	}
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}

	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		cat = inferCatalogCategory(templateID)
	}

	if cat == CatalogCategoryFabao {
		if strings.EqualFold(container, "material") {
			return "", errors.New("法宝不能发放到材料背包，请选择随身背包、仓库或已佩法宝")
		}
		if count < 1 || count > maxEquipGrantBatch {
			return "", fmt.Errorf("单次法宝发放数量必须在 1 至 %d 之间", maxEquipGrantBatch)
		}
		freeSlots := make([]int16, 0, capacity)
		for slot := int16(1); slot <= capacity; slot++ {
			if it := inv.Slots[slot]; it == nil {
				freeSlots = append(freeSlots, slot)
			}
		}
		if len(freeSlots) < int(count) {
			return "", fmt.Errorf("目标容器空位不足（需要 %d 格，当前仅余 %d 格）", count, len(freeSlots))
		}

		var itemName string
		for i := 0; i < int(count); i++ {
			item, _, err := BuildCatalogItem(CatalogCategoryFabao, templateID, 1, bind)
			if err != nil {
				return "", err
			}
			if fabaoSpec != nil {
				if err := ApplyFabaoCustomSpec(item, fabaoSpec); err != nil {
					return "", err
				}
			}
			itemName = item.Name
			inv.Slots[freeSlots[i]] = item
		}
		return itemName, nil
	}

	if cat == CatalogCategoryFabaoMaterial && strings.EqualFold(container, "material") {
		return "", errors.New("法宝材料为随身道具，请发放到随身背包或仓库")
	}

	if cat == CatalogCategoryEquip {
		if strings.EqualFold(container, "material") {
			return "", errors.New("装备不能发放到材料背包，请选择随身背包或仓库")
		}
		if count < 1 || count > maxEquipGrantBatch {
			return "", fmt.Errorf("单次装备发放数量必须在 1 至 %d 之间", maxEquipGrantBatch)
		}
		freeSlots := make([]int16, 0, capacity)
		for slot := int16(1); slot <= capacity; slot++ {
			if it := inv.Slots[slot]; it == nil {
				freeSlots = append(freeSlots, slot)
			}
		}
		if len(freeSlots) < int(count) {
			return "", fmt.Errorf("目标容器空位不足（需要 %d 格，当前仅余 %d 格）", count, len(freeSlots))
		}

		var itemName string
		for i := 0; i < int(count); i++ {
			item, _, err := BuildCatalogItem(CatalogCategoryEquip, templateID, 1, bind)
			if err != nil {
				return "", err
			}
			if equipSpec != nil {
				if err := ApplyEquipCustomSpec(item, equipSpec); err != nil {
					return "", err
				}
			}
			itemName = item.Name
			inv.Slots[freeSlots[i]] = item
		}
		return itemName, nil
	}

	if cat == CatalogCategoryFeather {
		if strings.EqualFold(container, "material") {
			return "", errors.New("成品羽毛不能发放到材料背包，请选择随身背包或仓库")
		}
		if count < 1 || count > maxEquipGrantBatch {
			return "", fmt.Errorf("单次成品羽毛发放数量必须在 1 至 %d 之间", maxEquipGrantBatch)
		}
		freeSlots := make([]int16, 0, capacity)
		for slot := int16(1); slot <= capacity; slot++ {
			if it := inv.Slots[slot]; it == nil {
				freeSlots = append(freeSlots, slot)
			}
		}
		if len(freeSlots) < int(count) {
			return "", fmt.Errorf("目标容器空位不足（需要 %d 格，当前仅余 %d 格）", count, len(freeSlots))
		}

		var itemName string
		for i := 0; i < int(count); i++ {
			item, _, err := BuildCatalogItem(CatalogCategoryFeather, templateID, 1, bind)
			if err != nil {
				return "", err
			}
			if featherSpec != nil {
				if err := ApplyFeatherCustomSpec(item, featherSpec); err != nil {
					return "", err
				}
			}
			itemName = item.Name
			inv.Slots[freeSlots[i]] = item
		}
		return itemName, nil
	}

	if count < 1 || count > maxStackGrantBatch {
		return "", fmt.Errorf("单次可堆叠物品发放数量必须在 1 至 %d 之间", maxStackGrantBatch)
	}

	proto, _, err := BuildCatalogItem(cat, templateID, 1, bind)
	if err != nil {
		return "", err
	}
	maxStack := proto.MaxStack
	if maxStack <= 0 {
		maxStack = catalogDefaultMaxStack
	}
	normID := config.NormalizeItemTemplateID(proto.TemplateID)

	partialSlots := make([]int16, 0)
	emptySlots := make([]int16, 0)
	var freeRoom int64

	for slot := int16(1); slot <= capacity; slot++ {
		existing := inv.Slots[slot]
		if existing == nil {
			emptySlots = append(emptySlots, slot)
			freeRoom += int64(maxStack)
			continue
		}
		if existing.Type == app.ItemTypeEquip || existing.Slot != app.EquipSlotNone || existing.IsBind != bind {
			continue
		}
		if config.NormalizeItemTemplateID(existing.TemplateID) != normID {
			continue
		}
		exMax := existing.MaxStack
		if exMax <= 0 {
			exMax = maxStack
		}
		if existing.Count < exMax {
			partialSlots = append(partialSlots, slot)
			freeRoom += int64(exMax - existing.Count)
		}
	}

	if freeRoom < int64(count) {
		return "", errors.New("目标容器空间不足，无法容纳全部发放物品")
	}

	remain := count
	for _, slot := range partialSlots {
		if remain <= 0 {
			break
		}
		existing := inv.Slots[slot]
		exMax := existing.MaxStack
		if exMax <= 0 {
			exMax = maxStack
			existing.MaxStack = exMax
		}
		add := exMax - existing.Count
		if add > remain {
			add = remain
		}
		existing.Count += add
		remain -= add
	}

	for _, slot := range emptySlots {
		if remain <= 0 {
			break
		}
		stackCnt := remain
		if stackCnt > maxStack {
			stackCnt = maxStack
		}
		item, _, err := BuildCatalogItem(cat, templateID, stackCnt, bind)
		if err != nil {
			return "", err
		}
		inv.Slots[slot] = item
		remain -= stackCnt
	}

	return proto.Name, nil
}

func (s *Server) handleCharacterItems(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req characterItemsRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	container := strings.ToLower(strings.TrimSpace(req.Container))
	if action != "grant" && action != "remove" && action != "edit" && action != "set_display_slot" {
		WriteError(w, http.StatusBadRequest, "invalid_action", "物品操作类型仅支持 grant、edit、remove 或 set_display_slot")
		return
	}
	if action == "grant" && container == "equipment" {
		WriteError(w, http.StatusBadRequest, "invalid_container", "发放物品仅支持 bag、material、storage 或 fabao")
		return
	}
	if action == "set_display_slot" && container != "fabao" {
		WriteError(w, http.StatusBadRequest, "invalid_container", "设置环绕展示槽位仅适用于 fabao 容器")
		return
	}

	rec, err := s.gameStore.GetCharacter(charID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_get_error", "读取角色存档失败")
		return
	}
	if rec.Revision != req.Revision {
		WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		return
	}

	p, err := loadPlayerForAdmin(rec)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_decode_error", "解析角色扩展存档失败")
		return
	}

	auditDetail := map[string]any{
		"action":    action,
		"container": container,
	}

	if container == "fabao" {
		fb := p.EnsureFabao()
		validateFabaoSlots := func(slots [fabao.EquipSlotCount]*app.Item) error {
			counts := make(map[int8]int, fabao.EquipSlotCount)
			for _, it := range slots {
				if it == nil {
					continue
				}
				kind := fabao.TemplateKindIndex(it.TemplateID)
				if kind <= 0 {
					continue
				}
				counts[kind]++
				if counts[kind] > fabao.MaxSameKindEquipped {
					return fmt.Errorf("同种类法宝最多只能同时佩戴%d件", fabao.MaxSameKindEquipped)
				}
			}
			return nil
		}
		switch action {
		case "grant":
			cat := strings.ToLower(strings.TrimSpace(req.Category))
			if cat == "" {
				cat = inferCatalogCategory(req.TemplateID)
			}
			if cat != CatalogCategoryFabao {
				WriteError(w, http.StatusBadRequest, "invalid_container", "已佩法宝栏位仅支持发放成品法宝")
				return
			}
			if req.Count < 1 || req.Count > int32(fabao.EquipSlotCount) {
				WriteError(w, http.StatusBadRequest, "item_grant_failed", fmt.Sprintf("已佩法宝栏位单次发放数量必须在 1 至 %d 之间", fabao.EquipSlotCount))
				return
			}
			freeIndices := make([]int, 0, fabao.EquipSlotCount)
			for i := 0; i < fabao.EquipSlotCount; i++ {
				if fb.Slots[i] == nil {
					freeIndices = append(freeIndices, i)
				}
			}
			if len(freeIndices) < int(req.Count) {
				WriteError(w, http.StatusBadRequest, "item_grant_failed", fmt.Sprintf("已佩法宝栏位空位不足（需要 %d 格，当前仅余 %d 格）", req.Count, len(freeIndices)))
				return
			}
			nextSlots := fb.Slots
			var itemName string
			for i := 0; i < int(req.Count); i++ {
				item, _, buildErr := BuildCatalogItem(CatalogCategoryFabao, req.TemplateID, 1, req.Bind)
				if buildErr != nil {
					WriteError(w, http.StatusBadRequest, "item_grant_failed", buildErr.Error())
					return
				}
				if req.FabaoSpec != nil {
					if specErr := ApplyFabaoCustomSpec(item, req.FabaoSpec); specErr != nil {
						WriteError(w, http.StatusBadRequest, "item_grant_failed", specErr.Error())
						return
					}
				}
				itemName = item.Name
				nextSlots[freeIndices[i]] = item
			}
			if limitErr := validateFabaoSlots(nextSlots); limitErr != nil {
				WriteError(w, http.StatusBadRequest, "same_kind_limit", limitErr.Error())
				return
			}
			fb.Slots = nextSlots
			if fb.DisplaySlot < 0 && len(freeIndices) > 0 {
				fb.DisplaySlot = int8(freeIndices[0])
			}
			auditDetail["category"] = cat
			auditDetail["template_id"] = req.TemplateID
			auditDetail["item_name"] = itemName
			auditDetail["count"] = req.Count
			auditDetail["bind"] = req.Bind
			if req.FabaoSpec != nil {
				auditDetail["fabao_spec"] = req.FabaoSpec
			}

		case "edit":
			if req.Slot == nil || *req.Slot < 1 || int(*req.Slot) > fabao.EquipSlotCount {
				WriteError(w, http.StatusBadRequest, "invalid_slot", fmt.Sprintf("法宝栏位编号必须在 1 至 %d 之间", fabao.EquipSlotCount))
				return
			}
			idx := int(*req.Slot) - 1
			target := fb.Slots[idx]
			if target == nil {
				WriteError(w, http.StatusNotFound, "slot_empty", "指定法宝栏位当前为空")
				return
			}
			if req.FabaoSpec == nil {
				WriteError(w, http.StatusBadRequest, "invalid_fabao_spec", "编辑法宝时必须提供 fabao_spec 参数")
				return
			}
			candidate, cloneErr := cloneItemForEdit(target)
			if cloneErr != nil {
				WriteError(w, http.StatusInternalServerError, "item_clone_failed", "复制法宝实例失败")
				return
			}
			if editErr := ApplyFabaoCustomSpec(candidate, req.FabaoSpec); editErr != nil {
				WriteError(w, http.StatusBadRequest, "item_edit_failed", editErr.Error())
				return
			}
			nextSlots := fb.Slots
			nextSlots[idx] = candidate
			if limitErr := validateFabaoSlots(nextSlots); limitErr != nil {
				WriteError(w, http.StatusBadRequest, "same_kind_limit", limitErr.Error())
				return
			}
			fb.Slots[idx] = candidate
			auditDetail["slot"] = *req.Slot
			auditDetail["is_fabao"] = true
			auditDetail["template_id"] = candidate.TemplateID
			auditDetail["item_name"] = candidate.Name
			auditDetail["quality"] = candidate.Quality
			auditDetail["required_level"] = candidate.RequiredLevel
			auditDetail["fabao_append_level"] = candidate.FabaoAppendLevel

		case "remove":
			if req.Slot == nil || *req.Slot < 1 || int(*req.Slot) > fabao.EquipSlotCount {
				WriteError(w, http.StatusBadRequest, "invalid_slot", fmt.Sprintf("法宝栏位编号必须在 1 至 %d 之间", fabao.EquipSlotCount))
				return
			}
			idx := int(*req.Slot) - 1
			target := fb.Slots[idx]
			if target == nil {
				WriteError(w, http.StatusNotFound, "slot_empty", "指定法宝栏位当前为空")
				return
			}
			auditDetail["slot"] = *req.Slot
			auditDetail["template_id"] = target.TemplateID
			auditDetail["item_name"] = target.Name
			fb.Slots[idx] = nil
			if int(fb.DisplaySlot) == idx {
				fb.DisplaySlot = -1
				for i := 0; i < fabao.EquipSlotCount; i++ {
					if fb.Slots[i] != nil {
						fb.DisplaySlot = int8(i)
						break
					}
				}
			}

		case "set_display_slot":
			if req.DisplaySlot == nil {
				WriteError(w, http.StatusBadRequest, "invalid_display_slot", "缺少 display_slot 参数")
				return
			}
			ds := *req.DisplaySlot
			if ds < -1 || int(ds) >= fabao.EquipSlotCount {
				WriteError(w, http.StatusBadRequest, "invalid_display_slot", fmt.Sprintf("display_slot 必须为 -1（隐藏）或 0 至 %d", fabao.EquipSlotCount-1))
				return
			}
			if ds >= 0 && fb.Slots[ds] == nil {
				WriteError(w, http.StatusBadRequest, "slot_empty", "目标法宝栏位当前为空，无法设为环绕展示")
				return
			}
			fb.DisplaySlot = ds
			auditDetail["display_slot"] = ds
		}
	} else {
		inv, defaultCap, invErr := selectPlayerInventory(p, container)
		if invErr != nil {
			WriteError(w, http.StatusBadRequest, "invalid_container", invErr.Error())
			return
		}

		switch action {
		case "grant":
			itemName, grantErr := grantItemsToInventory(inv, defaultCap, container, req.Category, req.TemplateID, req.Count, req.Bind, req.EquipSpec, req.FeatherSpec, req.FabaoSpec)
			if grantErr != nil {
				WriteError(w, http.StatusBadRequest, "item_grant_failed", grantErr.Error())
				return
			}
			auditDetail["category"] = req.Category
			auditDetail["template_id"] = req.TemplateID
			auditDetail["item_name"] = itemName
			auditDetail["count"] = req.Count
			auditDetail["bind"] = req.Bind
			if req.EquipSpec != nil {
				auditDetail["equip_spec"] = req.EquipSpec
			}
			if req.FeatherSpec != nil {
				auditDetail["feather_spec"] = req.FeatherSpec
			}
			if req.FabaoSpec != nil {
				auditDetail["fabao_spec"] = req.FabaoSpec
			}

		case "edit":
			if container == "material" {
				WriteError(w, http.StatusBadRequest, "invalid_container", "材料背包不支持编辑装备、法宝或羽毛属性")
				return
			}
			if req.Slot == nil || *req.Slot <= 0 {
				WriteError(w, http.StatusBadRequest, "invalid_slot", "编辑时必须提供有效的槽位编号")
				return
			}
			slot := *req.Slot
			target := inv.Slots[slot]
			if target == nil {
				WriteError(w, http.StatusNotFound, "slot_empty", "指定槽位当前为空")
				return
			}
			candidate, cloneErr := cloneItemForEdit(target)
			if cloneErr != nil {
				WriteError(w, http.StatusInternalServerError, "item_clone_failed", "复制物品实例失败")
				return
			}
			if target.IsFabao() {
				if req.FabaoSpec == nil {
					WriteError(w, http.StatusBadRequest, "invalid_fabao_spec", "编辑法宝时必须提供 fabao_spec 参数")
					return
				}
				if editErr := ApplyFabaoCustomSpec(candidate, req.FabaoSpec); editErr != nil {
					WriteError(w, http.StatusBadRequest, "item_edit_failed", editErr.Error())
					return
				}
				inv.Slots[slot] = candidate
				auditDetail["slot"] = slot
				auditDetail["is_fabao"] = true
				auditDetail["template_id"] = candidate.TemplateID
				auditDetail["item_name"] = candidate.Name
				auditDetail["quality"] = candidate.Quality
				auditDetail["required_level"] = candidate.RequiredLevel
				auditDetail["fabao_append_level"] = candidate.FabaoAppendLevel
			} else if config.IsCraftedFeatherTemplateID(target.TemplateID) {
				if req.FeatherSpec == nil {
					WriteError(w, http.StatusBadRequest, "invalid_feather_spec", "编辑成品羽毛时必须提供 feather_spec 参数")
					return
				}
				if editErr := ApplyFeatherCustomSpec(candidate, req.FeatherSpec); editErr != nil {
					WriteError(w, http.StatusBadRequest, "item_edit_failed", editErr.Error())
					return
				}
				inv.Slots[slot] = candidate
				auditDetail["slot"] = slot
				auditDetail["is_feather"] = true
				auditDetail["template_id"] = candidate.TemplateID
				auditDetail["item_name"] = candidate.Name
				auditDetail["feather_tier"] = candidate.FeatherTier
				auditDetail["quality"] = candidate.Quality
			} else {
				if req.EquipSpec == nil {
					WriteError(w, http.StatusBadRequest, "invalid_equip_spec", "编辑装备时必须提供 equip_spec 属性参数")
					return
				}
				if editErr := ApplyEquipCustomSpec(candidate, req.EquipSpec); editErr != nil {
					WriteError(w, http.StatusBadRequest, "item_edit_failed", editErr.Error())
					return
				}
				if container == "equipment" {
					if reqErr := p.ValidateEquipRequirements(candidate); reqErr != nil {
						WriteError(w, http.StatusBadRequest, "equip_requirement_failed", "已穿戴装备不满足当前角色穿戴要求: "+reqErr.Error())
						return
					}
				}
				inv.Slots[slot] = candidate
				auditDetail["slot"] = slot
				auditDetail["template_id"] = candidate.TemplateID
				auditDetail["item_name"] = candidate.Name
				auditDetail["quality"] = candidate.Quality
				auditDetail["required_level"] = candidate.RequiredLevel
				auditDetail["append_stat_key"] = candidate.AppendStatKey
				auditDetail["append_level"] = candidate.AppendLevel
				auditDetail["socket_count"] = candidate.SocketCount
				if len(candidate.SpecialEffects) > 0 {
					auditDetail["special_effects"] = candidate.SpecialEffects
				}
			}

		case "remove":
			if req.Slot == nil || *req.Slot <= 0 {
				WriteError(w, http.StatusBadRequest, "invalid_slot", "移除物品时必须提供有效的槽位编号")
				return
			}
			slot := *req.Slot
			target := inv.Slots[slot]
			if target == nil {
				WriteError(w, http.StatusNotFound, "slot_empty", "指定槽位当前为空")
				return
			}
			auditDetail["slot"] = slot
			auditDetail["template_id"] = target.TemplateID
			auditDetail["item_name"] = target.Name
			auditDetail["count"] = target.Count
			delete(inv.Slots, slot)
		}
	}

	p.SyncMartialSoulSummary()
	p.RecalculateStats()
	outRec, err := p.ToRecord()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_encode_error", "序列化角色存档失败")
		return
	}
	outRec.CharID = rec.CharID
	outRec.AccountID = rec.AccountID
	outRec.SlotIndex = rec.SlotIndex
	outRec.Revision = req.Revision

	if err := s.gameStore.UpdateCharacterAdmin(outRec); err != nil {
		if errors.Is(err, storage.ErrRevisionConflict) {
			WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色物品变更失败")
		return
	}

	auditDetail["old_revision"] = req.Revision
	auditDetail["new_revision"] = outRec.Revision

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}

	s.recordAudit(r, "character.item_"+action, "character", strconv.FormatInt(int64(charID), 10), auditDetail)

	WriteJSON(w, http.StatusOK, map[string]any{
		"revision": outRec.Revision,
		"extended": buildCharacterExtendedDTO(p),
	})
}

type characterRawJSONRequest struct {
	Revision int64  `json:"revision"`
	RawJSON  string `json:"raw_json"`
}
