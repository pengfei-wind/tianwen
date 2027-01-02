package admin

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/player"
	"tw_wind/lib/skill"
	"tw_wind/lib/storage"
)

// CharacterTongXiuSkillDTO 角色单个通修或生活修炼技能的后台视图
type CharacterTongXiuSkillDTO struct {
	SkillID      int32  `json:"skill_id"`
	Name         string `json:"name"`
	Category     string `json:"category"` // tongxiu / equip_pct / life
	Level        int16  `json:"level"`
	MaxLevel     int16  `json:"max_level"`
	EffectiveCap int16  `json:"effective_cap"`
	EffectDesc   string `json:"effect_desc"`
}

// CharacterSectSkillDTO 角色单个本门派技能（门技或门修）的后台视图
type CharacterSectSkillDTO struct {
	SkillID  int32  `json:"skill_id"`
	Name     string `json:"name"`
	Tab      string `json:"tab"` // menji / menxiu
	Level    int16  `json:"level"`
	MaxLevel int16  `json:"max_level"`
}

type updateCharacterCultivationRequest struct {
	Revision            int64            `json:"revision"`
	CultAttackLevel     *int64           `json:"cult_attack_level"`
	CultDefenseLevel    *int64           `json:"cult_defense_level"`
	CultMagDefLevel     *int64           `json:"cult_mag_def_level"`
	CultSealResLevel    *int64           `json:"cult_seal_res_level"`
	PetCultAttackLevel  *int64           `json:"pet_cult_attack_level"`
	PetCultDefenseLevel *int64           `json:"pet_cult_defense_level"`
	PetCultMagDefLevel  *int64           `json:"pet_cult_mag_def_level"`
	PetCultSealResLevel *int64           `json:"pet_cult_seal_res_level"`
	TongXiuLevels       map[string]int16 `json:"tongxiu_levels"`
	SectSkillLevels     map[string]int16 `json:"sect_skill_levels"`
}

func tongXiuCategory(spec skill.TongXiuSpec) string {
	if spec.EffectiveTab() == skill.TabLife {
		return "life"
	}
	if spec.MaxLevel > 0 && spec.MaxLevel <= 12 {
		return "equip_pct"
	}
	return "tongxiu"
}

func tongXiuEffectDesc(spec skill.TongXiuSpec) string {
	if spec.CustomDesc != "" {
		return spec.CustomDesc
	}
	return fmt.Sprintf("永久提升自身%s，每级提升%d点。", spec.EffectUnitLabel, spec.EffectPerLevel)
}

func findPlayerSkillLevel(skills map[int32]*player.LearnedSkill, skillID int32, name string) int16 {
	if len(skills) == 0 {
		return 0
	}
	if sk := skills[skillID]; sk != nil {
		return sk.Level
	}
	for _, sk := range skills {
		if sk != nil && sk.Name == name {
			return sk.Level
		}
	}
	return 0
}

func exportCharacterTongXiuSkills(p *app.Player) []CharacterTongXiuSkillDTO {
	specs := skill.AllTongXiuSpecs()
	out := make([]CharacterTongXiuSkillDTO, 0, len(specs))
	var playerLevel int
	var skills map[int32]*player.LearnedSkill
	if p != nil {
		playerLevel = int(p.Level)
		skills = p.Skills.Skills
	}
	for _, spec := range specs {
		out = append(out, CharacterTongXiuSkillDTO{
			SkillID:      spec.SkillID,
			Name:         spec.Name,
			Category:     tongXiuCategory(spec),
			Level:        findPlayerSkillLevel(skills, spec.SkillID, spec.Name),
			MaxLevel:     spec.MaxLevel,
			EffectiveCap: skill.TongXiuEffectiveCap(spec, playerLevel),
			EffectDesc:   tongXiuEffectDesc(spec),
		})
	}
	return out
}

type sectSkillMeta struct {
	skillID  int32
	name     string
	tab      string
	maxLevel int16
}

func collectSectSkillMetas(sectCode int) []sectSkillMeta {
	if sectCode < int(app.SectWushuang) || sectCode > int(app.SectTianxuan) {
		return nil
	}
	out := make([]sectSkillMeta, 0)
	for _, tab := range []int{skill.TabMenJi, skill.TabMenXiu} {
		tabName := "menji"
		if tab == skill.TabMenXiu {
			tabName = "menxiu"
		}
		pageCount := skill.PageCount(sectCode, tab)
		for page := 0; page < pageCount; page++ {
			rows := skill.ListRows(sectCode, tab, page)
			for idx, row := range rows {
				clientID := skill.ResolveClientID(sectCode, tab, page, idx, row.Name)
				out = append(out, sectSkillMeta{
					skillID:  clientID,
					name:     row.Name,
					tab:      tabName,
					maxLevel: row.MaxLevel,
				})
			}
		}
	}
	return out
}

func exportCharacterSectSkills(p *app.Player) []CharacterSectSkillDTO {
	if p == nil {
		return make([]CharacterSectSkillDTO, 0)
	}
	metas := collectSectSkillMetas(int(p.SectCode))
	out := make([]CharacterSectSkillDTO, 0, len(metas))
	for _, m := range metas {
		out = append(out, CharacterSectSkillDTO{
			SkillID:  m.skillID,
			Name:     m.name,
			Tab:      m.tab,
			Level:    findPlayerSkillLevel(p.Skills.Skills, m.skillID, m.name),
			MaxLevel: m.maxLevel,
		})
	}
	return out
}

func validateCultivationRange(label string, val *int64) error {
	if val != nil && (*val < 0 || *val > maxCultivationLevel) {
		return fmt.Errorf("%s等级必须在 0 至 %d 之间", label, maxCultivationLevel)
	}
	return nil
}

func (s *Server) handleUpdateCharacterCultivation(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req updateCharacterCultivationRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}
	for _, pair := range []struct {
		label string
		val   *int64
	}{
		{"攻击修炼", req.CultAttackLevel},
		{"防御修炼", req.CultDefenseLevel},
		{"法防修炼", req.CultMagDefLevel},
		{"抗封修炼", req.CultSealResLevel},
		{"宠物攻击修炼", req.PetCultAttackLevel},
		{"宠物防御修炼", req.PetCultDefenseLevel},
		{"宠物法防修炼", req.PetCultMagDefLevel},
		{"宠物抗封修炼", req.PetCultSealResLevel},
	} {
		if err := validateCultivationRange(pair.label, pair.val); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_field", err.Error())
			return
		}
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
	if p.Skills.Skills == nil {
		p.Skills.Skills = make(map[int32]*player.LearnedSkill)
	}

	changedCult := make([]string, 0, 8)
	if req.CultAttackLevel != nil {
		p.Cultivations.AttackLevel = int8(*req.CultAttackLevel)
		changedCult = append(changedCult, "cult_attack_level")
	}
	if req.CultDefenseLevel != nil {
		p.Cultivations.DefenseLevel = int8(*req.CultDefenseLevel)
		changedCult = append(changedCult, "cult_defense_level")
	}
	if req.CultMagDefLevel != nil {
		p.Cultivations.MagDefLevel = int8(*req.CultMagDefLevel)
		changedCult = append(changedCult, "cult_mag_def_level")
	}
	if req.CultSealResLevel != nil {
		p.Cultivations.SealResLevel = int8(*req.CultSealResLevel)
		changedCult = append(changedCult, "cult_seal_res_level")
	}
	if req.PetCultAttackLevel != nil {
		p.PetCultivations.AttackLevel = int8(*req.PetCultAttackLevel)
		changedCult = append(changedCult, "pet_cult_attack_level")
	}
	if req.PetCultDefenseLevel != nil {
		p.PetCultivations.DefenseLevel = int8(*req.PetCultDefenseLevel)
		changedCult = append(changedCult, "pet_cult_defense_level")
	}
	if req.PetCultMagDefLevel != nil {
		p.PetCultivations.MagDefLevel = int8(*req.PetCultMagDefLevel)
		changedCult = append(changedCult, "pet_cult_mag_def_level")
	}
	if req.PetCultSealResLevel != nil {
		p.PetCultivations.SealResLevel = int8(*req.PetCultSealResLevel)
		changedCult = append(changedCult, "pet_cult_seal_res_level")
	}

	changedTongXiu := make(map[string]int16)
	for name, lvl := range req.TongXiuLevels {
		spec, ok := skill.LookupTongXiuSpec(name)
		if !ok {
			WriteError(w, http.StatusBadRequest, "invalid_skill", fmt.Sprintf("未知的通修或生活修炼技能：%s", name))
			return
		}
		if lvl < 0 || lvl > spec.MaxLevel {
			WriteError(w, http.StatusBadRequest, "invalid_field", fmt.Sprintf("技能 %s 等级必须在 0 至 %d 之间", name, spec.MaxLevel))
			return
		}
		for k, sk := range p.Skills.Skills {
			if sk == nil || k == spec.SkillID || sk.Name == spec.Name {
				delete(p.Skills.Skills, k)
			}
		}
		if lvl > 0 {
			p.Skills.Skills[spec.SkillID] = &player.LearnedSkill{
				SkillID: spec.SkillID,
				Name:    spec.Name,
				Level:   lvl,
			}
		}
		changedTongXiu[name] = lvl
	}

	changedSectSkills := make(map[string]int16)
	if len(req.SectSkillLevels) > 0 {
		allowed := make(map[string]sectSkillMeta)
		for _, m := range collectSectSkillMetas(int(p.SectCode)) {
			allowed[m.name] = m
		}
		for name, lvl := range req.SectSkillLevels {
			m, ok := allowed[name]
			if !ok {
				WriteError(w, http.StatusBadRequest, "invalid_skill", fmt.Sprintf("技能 %s 不属于当前角色门派", name))
				return
			}
			if lvl < 0 || lvl > m.maxLevel {
				WriteError(w, http.StatusBadRequest, "invalid_field", fmt.Sprintf("技能 %s 等级必须在 0 至 %d 之间", name, m.maxLevel))
				return
			}
			var prev *player.LearnedSkill
			for k, sk := range p.Skills.Skills {
				if sk == nil {
					delete(p.Skills.Skills, k)
					continue
				}
				if k == m.skillID || sk.Name == m.name {
					if prev == nil {
						cp := *sk
						prev = &cp
					}
					delete(p.Skills.Skills, k)
				}
			}
			if lvl > 0 {
				entry := &player.LearnedSkill{
					SkillID: m.skillID,
					Name:    m.name,
					Level:   lvl,
				}
				if prev != nil {
					entry.Proficiency = prev.Proficiency
					entry.CostType = prev.CostType
					entry.CostValue = prev.CostValue
					entry.AutoCast = prev.AutoCast
				} else if logic := config.GetSkillLogic(m.name); logic != nil {
					if logic.CostMaxHPRate > 0 {
						entry.CostType = 1
						entry.CostValue = int32(math.Round(logic.CostMaxHPRate * 100))
					} else if logic.CostMP > 0 {
						entry.CostValue = logic.CostMP
					}
				}
				p.Skills.Skills[m.skillID] = entry
			}
			changedSectSkills[name] = lvl
		}
	}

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
		switch {
		case errors.Is(err, storage.ErrRevisionConflict):
			WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色存档失败")
		}
		return
	}

	p.Revision = outRec.Revision
	p.LastSaveTime = outRec.UpdatedAt

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}
	app.InvalidatePowerRankCache()

	s.recordAudit(r, "character.cultivation.update", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"cult_fields":  changedCult,
		"tongxiu":      changedTongXiu,
		"sect_skills":  changedSectSkills,
		"old_revision": req.Revision,
		"new_revision": outRec.Revision,
	})

	rawJSON := "{}"
	if len(outRec.Data) > 0 {
		rawJSON = string(outRec.Data)
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"character": buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":  buildCharacterExtendedDTO(p),
		"raw_json":  rawJSON,
	})
}
