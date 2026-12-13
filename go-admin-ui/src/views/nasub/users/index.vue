<template>
  <PageContainer card class="supplier-accounts-panel">
    <header class="suppliers-header">
      <h1>{{ $t('nasub.users.title') }}</h1>
      <el-form :model="table.query" class="suppliers-header-actions" @submit.prevent="table.search">
        <el-select
          v-model="table.query.supplierGroupId"
          class="supplier-group-filter"
          :aria-label="$t('nasub.users.affiliationGroup')"
          :placeholder="$t('nasub.users.allGroups')"
          :loading="supplierGroupsLoading"
          clearable
        >
          <el-option :value="-1" :label="$t('nasub.users.unassignedGroup')" />
          <el-option v-for="group in supplierGroups" :key="group.id" :value="group.id" :label="group.name" />
        </el-select>
        <el-select
          v-model="table.query.status"
          class="supplier-status-filter"
          :aria-label="$t('nasub.users.status')"
          :placeholder="$t('nasub.users.allStatus')"
          clearable
        >
          <el-option value="2" :label="$t('nasub.users.enabled')" />
          <el-option value="1" :label="$t('nasub.users.disabled')" />
        </el-select>
        <el-input
          v-model="table.query.keyword"
          class="supplier-keyword"
          :aria-label="$t('nasub.users.searchPlaceholder')"
          :placeholder="$t('nasub.users.searchPlaceholder')"
          clearable
        >
          <template #append>
            <el-button native-type="submit" :loading="table.loading" :aria-label="$t('common.search')" :title="$t('common.search')">
              <i class="ri-search-line" aria-hidden="true" />
            </el-button>
          </template>
        </el-input>
        <el-button @click="table.resetQuery()">{{ $t('common.reset') }}</el-button>
        <el-button v-permisaction="['nasub:supplierGroups:edit']" @click="openGroupManagement">
          <i class="ri-folder-user-line" aria-hidden="true" />{{ $t('nasub.users.manageGroups') }}
        </el-button>
        <el-button v-permisaction="['nasub:users:supplier']" type="primary" @click="openCreate">
          <i class="ri-add-line" aria-hidden="true" />{{ $t('nasub.users.createTitle') }}
        </el-button>
      </el-form>
    </header>
    <el-row :gutter="16">
      <el-col :span="24" :xs="24">
        <ProTable :table="table" row-key="userId" :actions-width="180" actions-align="center" :panels="false">
          <el-table-column :label="$t('nasub.users.id')" prop="userId" min-width="75" />
          <el-table-column :label="$t('nasub.users.username')" prop="username" min-width="140" show-overflow-tooltip />
          <el-table-column :label="$t('nasub.users.nickName')" prop="nickName" min-width="125" show-overflow-tooltip />
          <el-table-column :label="$t('nasub.users.level')" prop="roleName" min-width="100" align="center">
            <template #default="{ row }">
              <el-tag :type="roleTag(row)" size="small" disable-transitions>{{ roleText(row) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.affiliationGroup')" prop="supplierGroupName" min-width="125" align="center" show-overflow-tooltip>
            <template #default="{ row }">
              <el-dropdown
                v-if="canEditSupplierGroups"
                class="supplier-group-dropdown"
                popper-class="supplier-group-options"
                trigger="click"
                placement="bottom"
                :show-arrow="false"
                :max-height="320"
                :persistent="false"
                :disabled="groupAssignmentSaving"
                teleported
                @visible-change="(visible: boolean) => visible && loadSupplierGroups()"
                @command="(groupId: number) => changeSupplierGroup(row, groupId)"
              >
                <el-button
                  link
                  type="primary"
                  class="supplier-group-link"
                  :disabled="groupAssignmentSaving"
                  :title="$t('nasub.users.assignGroup')"
                  @click.stop
                >
                  <span class="supplier-group-link-label" :title="row.supplierGroupName">
                    {{ row.supplierGroupName || $t('nasub.users.unassignedGroup') }}
                  </span>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item v-if="supplierGroupsLoading" disabled>{{ $t('common.loading') }}</el-dropdown-item>
                    <el-dropdown-item v-else-if="supplierGroupsError" disabled>{{ $t('nasub.users.groupsFailed') }}</el-dropdown-item>
                    <el-dropdown-item v-else-if="!supplierGroups.length" disabled>{{ $t('nasub.users.noGroups') }}</el-dropdown-item>
                    <template v-else>
                      <el-dropdown-item
                        v-for="group in supplierGroups"
                        :key="group.id"
                        :command="group.id"
                        :disabled="group.id === (row.supplierGroupId ?? 0)"
                        :aria-current="group.id === (row.supplierGroupId ?? 0) ? 'true' : undefined"
                      >
                        <span class="supplier-group-option-label">{{ group.name }}</span>
                        <i v-if="group.id === (row.supplierGroupId ?? 0)" class="ri-check-line" aria-hidden="true" />
                      </el-dropdown-item>
                    </template>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
              <span v-else>{{ row.supplierGroupName || $t('nasub.users.unassignedGroup') }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewModelQuotes" :label="$t('modelQuotes.defaultDiscount')" min-width="210">
            <template #default="{ row }">
              <router-link
                v-if="row.supplierGroupId"
                :to="{ path: '/nasub/model-quotes', query: { groupId: row.supplierGroupId } }"
                class="supplier-rate-link"
                :title="$t('nasub.users.viewGroupQuotes', { group: row.supplierGroupName })"
                @click.stop
              >
                <span v-for="quote in row.groupDefaultQuotes" :key="quote.channelType" class="supplier-default-quote">
                  <span>{{ quoteFamily(quote.channelType, t).name }}</span>
                  <strong>{{ priceText(quote) }}</strong>
                </span>
                <span v-if="!row.groupDefaultQuotes?.length">{{ $t('nasub.users.noGroupQuotes') }}</span>
              </router-link>
              <span v-else>{{ $t('nasub.users.unassignedGroup') }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.actualChannels')" prop="channelCount" min-width="90">
            <template #default="{ row }">{{ displayCount(row.channelCount) }}</template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.subAccountCount')" prop="subAccountCount" min-width="90">
            <template #default="{ row }">{{ displayCount(row.subAccountCount) }}</template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.frozenUsage')" prop="frozenFaceUsd" min-width="155">
            <template #default="{ row }"><span class="supplier-money">{{ displayAmount(row.frozenFaceUsd) }}</span></template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.settledPayable')" prop="settledPayableUsd" min-width="155">
            <template #default="{ row }"><span class="supplier-money">{{ displayAmount(row.settledPayableUsd) }}</span></template>
          </el-table-column>
          <el-table-column v-if="table.rows.some(row => row.settledPayableCny)" :label="$t('nasub.users.settledPayableCny')" prop="settledPayableCny" min-width="150">
            <template #default="{ row }"><span class="supplier-money">¥{{ Number(row.settledPayableCny ?? 0).toFixed(4) }}</span></template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.status')" prop="status" width="90" align="center">
            <template #default="{ row }">
              <el-switch
                v-if="canEditSuppliers && row.userId !== 1"
                :model-value="row.status === '2'"
                :loading="pendingSupplierStatuses.has(row.userId)"
                :aria-label="`${$t('nasub.users.status')} · ${row.username}`"
                :title="$t(row.status === '2' ? 'nasub.users.enabled' : 'nasub.users.disabled')"
                @update:model-value="(enabled: boolean) => changeSupplierStatus(row, enabled)"
                @click.stop
              />
              <el-tag v-else :type="row.status === '2' ? 'success' : 'info'" size="small" disable-transitions>{{ $t(row.status === '2' ? 'nasub.users.enabled' : 'nasub.users.disabled') }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.madeAt')" prop="madeAt" min-width="145">
            <template #default="{ row }">{{ fmtMinute(row.madeAt * 1000) }}</template>
          </el-table-column>

          <template #actions="{ row }">
            <!-- 渠道管理：弹窗看该供应商名下的上号批次（主表，总代由后端按
                 家族展开，与行的家族合计同口径）；点标识进子表渠道明细 -->
            <el-button link type="primary" @click="openSup(row)">
              {{ $t('nasub.users.channelManage') }}
            </el-button>
            <!-- 修改：昵称/密码/类型（含子供应商——其昵称与密码也可在此纠正） -->
            <el-button
              v-permisaction="['nasub:users:update']"
              link
              type="primary"
              @click="openEdit(row)"
            >{{ $t('common.edit') }}</el-button>
            <el-button
              v-permisaction="['nasub:supplierGroups:edit']"
              link
              type="primary"
              :disabled="groupAssignmentSaving"
              @click="openGroupAssignment(row)"
            >{{ $t('nasub.users.assignGroup') }}</el-button>
            <!-- 登记结账/结账记录：子供应商不显示（用量归结到其总代，家族
                 同一本账——收付款动作在总代/供应商行做）；此前子供应商也有
                 入口，账单勾自己名下的批次，现按子账号口径收掉 -->
            <el-button
              v-if="row.level !== 3"
              v-permisaction="['nasub:users:settle']"
              link
              type="primary"
              @click="openSettle(row)"
            >{{ $t('nasub.users.settle') }}</el-button>
            <el-button
              v-if="row.level !== 3"
              v-permisaction="['nasub:users:settle']"
              link
              type="primary"
              @click="openPayments(row)"
            >{{ $t('nasub.users.payments') }}</el-button>
          </template>
        </ProTable>
      </el-col>
    </el-row>

    <p class="supplier-stats-hint">{{ $t('nasub.users.statsHint') }}</p>

    <!-- Account, supplier role and profile are created together. Suppliers
         manage their own sub-accounts; this form creates the parent account. -->
    <el-dialog
      v-model="make.visible"
      :title="$t('nasub.users.createTitle')"
      width="min(520px, calc(100vw - 32px))"
      top="6vh"
      append-to-body
      :close-on-click-modal="false"
      :close-on-press-escape="!make.submitting"
      :show-close="!make.submitting"
      class="ga-dlg supplier-create-dialog"
      @closed="make.reset"
    >
      <el-form :ref="make.bindFormRef" :model="make.model" :rules="make.rules" :disabled="make.submitting" label-position="top" class="supplier-create-form" @submit.prevent="make.submit">
        <el-form-item :label="$t('nasub.users.createUsername')" prop="username">
          <el-input v-model="make.model.username" :placeholder="$t('nasub.users.createUsernamePlaceholder')" maxlength="64" autocomplete="off" />
        </el-form-item>
        <el-form-item :label="$t('nasub.users.displayName')" prop="nickName">
          <el-input v-model="make.model.nickName" :placeholder="$t('nasub.users.displayNamePlaceholder')" maxlength="128" />
        </el-form-item>
        <div class="supplier-create-prices">
          <el-form-item :label="$t('nasub.users.costPrice')" prop="costPrice">
            <el-input-number v-model="make.model.costPrice" :placeholder="$t('nasub.users.costPricePlaceholder')" :controls="false" :min="0" :max="1e9" :precision="6" />
          </el-form-item>
          <el-form-item :label="$t('nasub.users.salePrice')" prop="salePrice">
            <el-input-number v-model="make.model.salePrice" :placeholder="$t('nasub.users.salePricePlaceholder')" :controls="false" :min="0" :max="1e9" :precision="6" />
          </el-form-item>
        </div>
        <p class="form-hint supplier-create-price-hint">{{ $t('nasub.users.profilePriceHint') }}</p>
        <el-form-item :label="$t('nasub.users.affiliationGroup')" prop="supplierGroupId">
          <el-select
            v-model="make.model.supplierGroupId"
            class="supplier-group-picker"
            :placeholder="$t('nasub.users.unassignedGroup')"
            :loading="supplierGroupsLoading"
            :disabled="supplierGroupsError"
            clearable
            filterable
          >
            <el-option v-for="group in supplierGroups" :key="group.id" :value="group.id" :label="group.name" />
          </el-select>
          <div v-if="supplierGroupsError" class="form-hint">
            {{ $t('nasub.users.groupsFailed') }}
            <el-button link type="primary" @click="loadSupplierGroups">{{ $t('common.refresh') }}</el-button>
          </div>
        </el-form-item>
        <el-form-item :label="$t('login.password')" prop="password">
          <el-input v-model="make.model.password" type="password" show-password maxlength="72" autocomplete="new-password" />
          <el-button link type="primary" class="supplier-create-generate" @click="make.model.password = generateSupplierPassword()">
            <i class="ri-refresh-line" aria-hidden="true" />
            {{ $t('nasub.users.generatePassword') }}
          </el-button>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button :disabled="make.submitting" @click="make.close">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="make.submitting" @click="make.submit">{{ $t('common.dialogConfirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- Editing account details never changes the role or supplier ownership. -->
    <el-dialog v-model="edit.visible" :title="$t('common.edit')" width="440px" top="6vh" append-to-body :close-on-click-modal="false" class="ga-dlg">
      <el-form :model="edit.model" label-width="auto" @submit.prevent>
        <el-form-item :label="$t('nasub.users.username')">
          <el-input :model-value="edit.model.username" disabled />
        </el-form-item>
        <el-form-item :label="$t('nasub.users.nickName')" required>
          <el-input v-model="edit.model.nickName" maxlength="128" />
        </el-form-item>
        <el-form-item :label="$t('nasub.users.newPwd')">
          <el-input v-model="edit.model.password" type="password" show-password maxlength="128" :placeholder="$t('nasub.users.newPwdHint')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="edit.visible = false">{{ $t('common.dialogCancel') }}</el-button>
        <el-button type="primary" :loading="edit.loading" :disabled="!editReady" @click="editRun">{{ $t('common.dialogConfirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- 第一步：登记结账 — 该供应商家族全部未结算的批次账单（上传批次 × 账单日：
         账单日期/批次/渠道分类/面额/折扣/结算金额），多选要结的账单。
         结算金额 = 出账时冻结的面额 × 折扣，与列表待结同口径。1000px：七列合计
         约 800px，窄了会横向滚动把勾选框挤出可视区 -->
    <el-dialog v-model="settle.visible" :title="$t('nasub.users.settle')" width="960px" top="6vh" append-to-body :close-on-click-modal="false" class="ga-dlg">
      <div class="items-box">
        <!-- 过滤条：批次标识和渠道分类，改变即回第一页重查 -->
        <div class="items-toolbar">
          <el-input
            v-model="itemQuery.label"
            clearable
            :placeholder="$t('nasub.channels.label')"
            class="filter-name"
            @change="searchItems"
          />
          <el-select v-model="itemQuery.type" clearable :placeholder="$t('nasub.upload.typePicker')" class="filter-select" @change="searchItems">
            <el-option v-for="tp in typeOptions" :key="tp.value" :value="tp.value" :label="tp.label" />
          </el-select>
        </div>
        <div class="items-toolbar">
          <span class="form-hint">
            {{ $t('nasub.users.checkedOf', { checked: checkedRows.length, total: settleItems?.count ?? 0 }) }}
            · {{ $t('nasub.users.remaining') }} {{ formatPayables(checkedPayable, checkedCny) }}
            · {{ $t('nasub.users.filteredPayable') }} {{ formatPayables(settleItems?.payableTotal, settleItems?.payableCnyTotal) }}
          </span>
        </div>
        <el-table
          ref="itemsTable"
          :data="itemRows"
          row-key="billId"
          size="small"
          max-height="300"
          @selection-change="onItemsSel"
        >
          <!-- reserve-selection：跨页保留勾选 -->
          <el-table-column type="selection" width="42" reserve-selection />
          <el-table-column :label="$t('nasub.bills.date')" width="105">
            <template #default="{ row }">
              <!-- 账单日点开渠道消耗明细（出账时冻结的逐渠道面额与结算金额） -->
              <el-link type="primary" :underline="false" class="time-link" @click="openBillDetail(row)">
                {{ row.billDate }}
              </el-link>
            </template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.batch')" min-width="170" show-overflow-tooltip>
            <template #default="{ row }">
              <span>{{ row.label }}</span>
              <span class="sub-id">#{{ row.supplyId }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="$t('nasub.upload.typePicker')" width="120">
            <template #default="{ row }">{{ channelTypeOf(row.type).name }}</template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.face')" width="110">
            <template #default="{ row }">{{ Number(row.faceUsd ?? 0).toFixed(5) }}</template>
          </el-table-column>
          <el-table-column :label="$t('nasub.channels.rateCol')" width="90">
            <template #default="{ row }">{{ row.payableCny ? '—' : row.rate }}</template>
          </el-table-column>
          <el-table-column :label="$t('nasub.users.remaining')" width="120">
            <template #default="{ row }">{{ formatPayables(row.payableUsd, row.payableCny) }}</template>
          </el-table-column>
        </el-table>
        <!-- 服务端分页常驻显示：与各列表页一致，勾选跨页保留 -->
        <Pagination
          :total="settleItems?.count ?? 0"
          :page="itemQuery.page"
          :limit="itemQuery.pageSize"
          @pagination="onItemsPage"
        />
      </div>
      <template #footer>
        <span class="form-hint settle-footer-hint">
          {{ $t('nasub.users.checkedOf', { checked: checkedRows.length, total: settleItems?.count ?? 0 }) }}
          · {{ $t('nasub.users.remaining') }} {{ formatPayables(checkedPayable, checkedCny) }}
        </span>
        <el-button @click="settle.visible = false">{{ $t('common.dialogCancel') }}</el-button>
        <el-button
          type="primary"
          :disabled="checkedRows.length === 0"
          @click="openSettleConfirm"
        >{{ $t('nasub.users.settleSelected') }}</el-button>
      </template>
    </el-dialog>

    <!-- 第二步：结算确认 — 勾选账单的面额/应付合计 + 汇率 → 支付金额（自动 =
         应付合计 ÷ 汇率，两位小数，允许修改）。消耗与面额随账单由服务端冻结，
         这里只展示勾选的合计 -->
    <el-dialog v-model="settleConfirm.visible" :title="$t('nasub.users.settleSelected')" width="560px" top="6vh" append-to-body :close-on-click-modal="false" class="ga-dlg">
      <el-descriptions :column="2" border size="small" class="recon-card">
        <el-descriptions-item :label="$t('nasub.users.settleBills')">
          {{ settleConfirm.billCount }}
        </el-descriptions-item>
        <el-descriptions-item :label="$t('nasub.channels.usedQuota')">
          {{ checkedFace.toFixed(5) }}
        </el-descriptions-item>
        <el-descriptions-item :label="$t('nasub.users.payable')" :span="2">
          {{ formatPayables(settleConfirm.autoAmount, settleConfirm.cnyAmount) }}
        </el-descriptions-item>
      </el-descriptions>
      <!-- 子行发起的登记：流水落在其总代名下，确认时说明去向 -->
      <div v-if="settle.level === 3" class="form-hint">{{ $t('nasub.users.settledByMasterHint') }}</div>
      <el-form :model="settle.model" label-width="auto">
        <el-form-item :label="$t('nasub.users.exchangeRate')" required>
          <el-input-number
            v-model="settle.model.exchangeRate"
            :min="0.0001"
            :max="10000"
            :precision="4"
            :step="0.1"
            class="rate-input"
          />
          <div class="form-hint">{{ $t('nasub.users.exchangeRateHint') }}</div>
        </el-form-item>
        <el-form-item :label="$t('nasub.users.payAmount')" required>
          <el-input-number v-model="settle.model.amountUsd" :min="0" :max="1e12" :precision="2" :step="100" />
          <el-button link type="primary" @click="applyAutoPayment">
            {{ $t('nasub.users.resetAuto') }}
          </el-button>
          <div class="form-hint">{{ $t('nasub.users.amountHint') }}</div>
        </el-form-item>
        <el-form-item :label="$t('nasub.users.paidAt')">
          <el-date-picker
            v-model="settle.model.paidAt"
            type="datetime"
            value-format="X"
            :clearable="true"
            :placeholder="$t('nasub.users.paidAtHint')"
          />
        </el-form-item>
        <el-form-item :label="$t('nasub.users.note')">
          <el-input v-model="settle.model.note" type="textarea" maxlength="200" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="settleConfirm.visible = false">{{ $t('common.dialogBack') }}</el-button>
        <el-button type="primary" :loading="settle.loading" @click="settleRun">{{ $t('common.dialogConfirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- All recorded payments of one supplier, newest first, with a date
         filter and paging; the total follows the filter. 布局与「渠道模板」弹窗
         同款 ProTable：搜索卡片（时间范围 + 重置/搜索右对齐）+ 表格卡片。 -->
    <el-dialog v-model="payments.visible" :title="paymentsTitle" width="960px" top="6vh" append-to-body class="ga-dlg">
      <el-row :gutter="16">
        <el-col :span="24" :xs="24">
          <ProTable :table="paymentsTable" row-key="id" :compact-search="false">
            <template #search>
              <el-form-item :label="$t('nasub.settlementLog.time')" class="is-wide">
                <el-date-picker v-model="payments.range" type="datetimerange" value-format="X" :clearable="false" />
              </el-form-item>
            </template>

            <!-- 消耗/面额/汇率随行冻结（面额 = 面额×折扣之和；支付金额 = 面额 ÷ 汇率，
                 两位小数）；列宽全部 min-width 弹性分配，避免失衡；旧数据未记则显示 — -->
            <el-table-column :label="$t('nasub.users.time')" min-width="150">
              <template #default="{ row }">
                <el-link type="primary" :underline="false" class="time-link" @click="openDetail(row)">
                  {{ fmtMinute((row.paidAt || row.createdAt) * 1000) }}
                </el-link>
              </template>
            </el-table-column>
            <el-table-column :label="$t('nasub.channels.usedQuota')" min-width="110">
              <template #default="{ row }">{{ row.usedUsd > 0 ? Number(row.usedUsd).toFixed(5) : '—' }}</template>
            </el-table-column>
            <el-table-column :label="$t('nasub.users.payable')" min-width="135">
              <template #default="{ row }">{{ row.settleUsd || row.settleCny ? formatPayables(row.settleUsd, row.settleCny) : '—' }}</template>
            </el-table-column>
            <el-table-column :label="$t('nasub.users.exchangeRate')" min-width="90">
              <template #default="{ row }">{{ row.exchangeRate > 0 ? row.exchangeRate : '—' }}</template>
            </el-table-column>
            <el-table-column :label="$t('nasub.users.payAmount')" min-width="120">
              <template #default="{ row }">
                <div class="amt-stack">
                  <span :class="{ 'amt-reversal': row.reversesId > 0 }">{{ netOf(row).toFixed(2) }}</span>
                  <el-tag v-if="row.reversesId > 0" size="small" type="danger" disable-transitions class="rev-tag">
                    {{ $t('nasub.users.reversedTag') }}#{{ row.reversesId }}
                  </el-tag>
                  <el-tag v-else-if="row.reversed > 0" size="small" type="warning" disable-transitions class="rev-tag">
                    {{ $t('nasub.settlementLog.reversedMark') }} {{ (-row.reversed).toFixed(2) }}
                  </el-tag>
                  <el-tag v-if="isBackfilled(row)" size="small" type="info" disable-transitions class="rev-tag">
                    {{ $t('nasub.settlementLog.backfillMark') }}
                  </el-tag>
                </div>
              </template>
            </el-table-column>
            <el-table-column :label="$t('nasub.users.note')" prop="note" min-width="160" show-overflow-tooltip />

            <!-- 窗口合计：当前筛选（全部行）的净结额。放 footer 槽里，跟分页
                 同一张数据卡片（settlement-log 页同款） -->
            <template #footer>
              <div v-if="paymentsTable.total > 0" class="payments-total">
                {{ $t('nasub.users.paymentsTotal') }}: {{ paymentsSumUsd.toFixed(5) }}
                <span class="form-hint">（{{ $t('nasub.settlementLog.windowSumHint') }}）</span>
              </div>
            </template>
          </ProTable>
        </el-col>
      </el-row>
    </el-dialog>

    <!-- 结账明细弹窗（流水行的时间点击打开）：共享组件
         SettlementDetailDialog——这笔结账覆盖了哪些批次账单；批次行的账单日
         可再展开渠道消耗明细（事件回页面自持的明细弹窗） -->
    <SettlementDetailDialog v-model:visible="detail.visible" :payment="detail.row" enable-bill-detail @bill-open="openDetailItem" />

    <!-- 账单渠道消耗明细弹窗（登记结账弹窗/结账明细的账单日点击打开） -->
    <SettleBillChannelsDialog v-model:visible="billDetail.visible" :user-id="billDetail.userId" :bill="billDetail.bill" />

    <!-- 名下批次弹窗（渠道管理）：与渠道管理页同一个主表面板
         （SuppliesPanel），数据按该供应商 user_id 收窄（总代含家族） -->
    <SupplierSuppliesDialog v-model:visible="sup.visible" :supplier="sup.supplier" />

    <el-dialog v-model="groupsVisible" :title="$t('nasub.users.manageGroups')" width="min(560px, calc(100vw - 24px))" append-to-body :close-on-click-modal="false" :close-on-press-escape="!groupForm.submitting" :show-close="!groupForm.submitting">
      <p class="form-hint supplier-group-intro">{{ $t('nasub.users.groupHint') }}</p>
      <el-alert v-if="supplierGroupsError" :title="$t('nasub.users.groupsFailed')" type="error" :closable="false">
        <el-button link type="primary" @click="loadSupplierGroups">{{ $t('common.refresh') }}</el-button>
      </el-alert>
      <el-form :ref="groupForm.bindFormRef" :model="groupForm.model" :rules="groupForm.rules" label-position="top" class="supplier-group-form" @submit.prevent="groupForm.submit">
        <el-form-item :label="$t(groupForm.isEdit ? 'nasub.users.renameGroup' : 'nasub.users.createGroup')" prop="name">
          <div class="supplier-group-editor">
            <el-input v-model="groupForm.model.name" :placeholder="$t('nasub.users.groupNamePlaceholder')" maxlength="64" :disabled="groupForm.submitting" />
            <el-button v-permisaction="['nasub:supplierGroups:edit']" native-type="submit" type="primary" :loading="groupForm.submitting">{{ $t(groupForm.isEdit ? 'common.save' : 'common.add') }}</el-button>
            <el-button v-if="groupForm.isEdit" :disabled="groupForm.submitting" @click="groupForm.reset">{{ $t('common.cancel') }}</el-button>
          </div>
        </el-form-item>
      </el-form>
      <div v-loading="supplierGroupsLoading" class="supplier-group-list">
        <div v-for="group in supplierGroups" :key="group.id" class="supplier-group-row">
          <div><strong>{{ group.name }}</strong><span>{{ $t('nasub.users.groupMemberCount', { count: group.supplierCount }) }}</span></div>
          <el-button v-permisaction="['nasub:supplierGroups:edit']" link type="primary" :disabled="groupForm.submitting" @click="startGroupRename(group)">{{ $t('nasub.users.renameGroup') }}</el-button>
        </div>
        <el-empty v-if="!supplierGroupsLoading && !supplierGroups.length" :description="$t('nasub.users.noGroups')" :image-size="64" />
      </div>
    </el-dialog>

    <el-dialog v-model="memberForm.visible" :title="$t('nasub.users.assignGroup')" width="min(440px, calc(100vw - 24px))" append-to-body :close-on-click-modal="false" :close-on-press-escape="!memberForm.submitting" :show-close="!memberForm.submitting" @closed="memberForm.reset">
      <el-alert v-if="supplierGroupsError" :title="$t('nasub.users.groupsFailed')" type="error" :closable="false">
        <el-button link type="primary" @click="loadSupplierGroups">{{ $t('common.refresh') }}</el-button>
      </el-alert>
      <el-form :ref="memberForm.bindFormRef" :model="memberForm.model" label-position="top">
        <el-form-item :label="$t('nasub.users.username')"><strong>{{ memberForm.model.username }}</strong></el-form-item>
        <el-form-item :label="$t('nasub.users.affiliationGroup')">
          <el-select v-model="memberForm.model.groupId" :loading="supplierGroupsLoading" :disabled="memberForm.submitting || supplierGroupsError" class="supplier-group-picker">
            <el-option v-for="group in supplierGroupOptions" :key="group.id" :value="group.id" :label="group.name" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button :disabled="memberForm.submitting" @click="memberForm.close">{{ $t('common.cancel') }}</el-button>
        <el-button v-permisaction="['nasub:supplierGroups:edit']" type="primary" :loading="memberForm.submitting" :disabled="supplierGroupsLoading || supplierGroupsError" @click="memberForm.submit">{{ $t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onActivated, onDeactivated, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'

import PageContainer from '@/components/PageContainer/index.vue'
import ProTable from '@/components/ProTable/index.vue'
import Pagination from '@/components/Pagination/index.vue'
import SupplierSuppliesDialog from '@/components/nasub/SupplierSuppliesDialog.vue'
import SettlementDetailDialog from '@/components/nasub/SettlementDetailDialog.vue'
import SettleBillChannelsDialog from '@/components/nasub/SettleBillChannelsDialog.vue'
import { useTable, useForm } from '@/composables'
import { fmtMinute } from '@/utils/format'
import { formatPayables } from '@/utils/settlement-amounts'
import { quoteFamily } from '../model-quotes/quoteFamilies'
import { useQuotePriceText } from '../model-quotes/useQuotePriceText'
import { CHANNEL_TYPE_CATALOG, channelTypeOf } from '@/constants/nasubChannelTypes'
import { useUserStore } from '@/stores/user'
import {
  listSuppliers, createSupplier, updateSupplier, updateSupplierStatus, recordSettlement, listSettlements,
  listSettleItems,
  type SettlementRow, type SettlementItemRow, type SupplierView,
  type SettleBillRow, type SettleBillsResp
} from '@/api/nasub'
import {
  listSupplierGroups, createSupplierGroup, updateSupplierGroup, assignSupplierGroup,
  type SupplierGroup
} from '@/api/nasub/supplier-groups'
// Must match the menu_name the backend serves, or keep-alive silently misses
defineOptions({ name: 'NaSubUsers' })

const { t } = useI18n()
const user = useUserStore()
const canViewModelQuotes = computed(() =>
  user.permisaction.some(permission => permission === '*:*:*' || permission === 'nasub:modelQuotes:list')
)
const priceText = useQuotePriceText()
const canEditSuppliers = computed(() =>
  user.permisaction.some(permission => permission === '*:*:*' || permission === 'nasub:users:update')
)
const canEditSupplierGroups = computed(() =>
  user.permisaction.some(permission => permission === '*:*:*' || permission === 'nasub:supplierGroups:edit')
)

// Supplier-only scope is fixed before pagination; resets cannot expose children.
const table = useTable<SupplierView, { keyword?: string; status?: string; supplierGroupId?: number }>({
  api: q => listSuppliers({
    keyword: q.keyword?.trim() || undefined,
    status: q.status || undefined,
    supplierGroupId: q.supplierGroupId || undefined,
    level: 2,
    includeStats: true,
    includeGroupQuoteRates: canViewModelQuotes.value || undefined,
    pageIndex: q.pageIndex, pageSize: q.pageSize
  }),
  idKey: 'userId',
  defaultQuery: () => ({ keyword: undefined, status: undefined, supplierGroupId: undefined })
})

const pendingSupplierStatuses = reactive(new Set<number>())
async function changeSupplierStatus(row: SupplierView, enabled: boolean) {
  if (!canEditSuppliers.value || row.userId === 1 || pendingSupplierStatuses.has(row.userId)) return
  pendingSupplierStatuses.add(row.userId)
  try {
    await ElMessageBox.confirm(
      t(enabled ? 'admin.sysUser.enableConfirm' : 'admin.sysUser.disableConfirm', { name: row.username }),
      t('common.notice'),
      { type: 'warning', confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel') }
    )
    const status = enabled ? '2' : '1'
    await updateSupplierStatus(row.userId, status)
    row.status = status
    ElMessage.success(t(enabled ? 'admin.sysUser.enableOk' : 'admin.sysUser.disableOk'))
    await table.getList()
  } catch {
    // The switch keeps its previous value if confirmation or the update fails.
  } finally {
    pendingSupplierStatuses.delete(row.userId)
  }
}

const displayCount = (value?: number) => typeof value === 'number' && Number.isFinite(value) ? value.toLocaleString() : '—'
const displayAmount = (value?: number) => typeof value === 'number' && Number.isFinite(value) ? '$' + value.toFixed(4) : '—'

const supplierGroups = ref<SupplierGroup[]>([])
const supplierGroupOptions = computed(() => [
  { id: 0, name: t('nasub.users.unassignedGroup') },
  ...supplierGroups.value
])
const supplierGroupsLoading = ref(false)
const supplierGroupsError = ref(false)
let supplierGroupRequest: Promise<boolean> | undefined
function loadSupplierGroups(): Promise<boolean> {
  if (supplierGroupRequest) return supplierGroupRequest
  supplierGroupsLoading.value = true
  supplierGroupsError.value = false
  supplierGroupRequest = (async() => {
    try {
      const response = await listSupplierGroups()
      supplierGroups.value = response.data ?? []
      return true
    } catch {
      supplierGroups.value = []
      supplierGroupsError.value = true
      return false
    } finally {
      supplierGroupsLoading.value = false
      supplierGroupRequest = undefined
    }
  })()
  return supplierGroupRequest
}
onMounted(() => { void loadSupplierGroups() })
let refreshOnReturn = false
onDeactivated(() => { refreshOnReturn = true })
onActivated(() => {
  if (refreshOnReturn) {
    refreshOnReturn = false
    void refreshSuppliers()
  }
})

async function refreshSuppliers() {
  await Promise.allSettled([table.getList(), loadSupplierGroups()])
}

const groupsVisible = ref(false)
const groupForm = useForm<{ id?: number; name: string }>({
  defaultModel: () => ({ id: undefined, name: '' }),
  idKey: 'id',
  rules: computed(() => ({
    name: [
      { required: true, whitespace: true, message: t('nasub.users.groupNameRequired'), trigger: 'blur' },
      { max: 64, message: t('nasub.users.groupNameLength'), trigger: 'blur' }
    ]
  })),
  submit: model => model.id
    ? updateSupplierGroup(model.id, { name: model.name.trim() })
    : createSupplierGroup({ name: model.name.trim() }),
  onSuccess: async() => {
    groupForm.reset()
    await refreshSuppliers()
  }
})
function openGroupManagement() {
  groupForm.reset()
  groupsVisible.value = true
  void loadSupplierGroups()
}
function startGroupRename(group: SupplierGroup) {
  groupForm.reset()
  Object.assign(groupForm.model, { id: group.id, name: group.name })
}

const groupAssignmentSaving = ref(false)
async function saveGroupAssignment(userId: number, groupId: number) {
  groupAssignmentSaving.value = true
  try {
    await assignSupplierGroup(userId, { groupId })
    ElMessage.success(t('nasub.users.groupAssignmentSaved'))
    await refreshSuppliers()
  } finally {
    groupAssignmentSaving.value = false
  }
}
async function changeSupplierGroup(row: SupplierView, groupId: number) {
  if (!canEditSupplierGroups.value || groupAssignmentSaving.value || groupId === (row.supplierGroupId ?? 0)) return
  try {
    await saveGroupAssignment(row.userId, groupId)
  } catch { /* The request interceptor reports the error. */ }
}

const memberForm = useForm<{ userId: number; username: string; groupId: number }>({
  defaultModel: () => ({ userId: 0, username: '', groupId: 0 }),
  submit: model => saveGroupAssignment(model.userId, model.groupId),
  successMessage: null
})
function openGroupAssignment(row: SupplierView) {
  memberForm.openCreate({ userId: row.userId, username: row.username, groupId: row.supplierGroupId ?? 0 })
  void loadSupplierGroups()
}

const accountRoleLabels: Record<string, string> = {
  admin: 'layout.accountRoles.admin',
  ops: 'layout.accountRoles.ops',
  nasub_portal: 'layout.accountRoles.supplier',
  nasub_portal_sub: 'layout.accountRoles.subAccount'
}
const roleText = (row: SupplierView) => {
  const label = row.roleKey && accountRoleLabels[row.roleKey]
  return label ? t(label) : row.roleName || row.roleKey || t('nasub.users.roleUnassigned')
}
const roleTag = (row: SupplierView) => row.roleKey === 'nasub_portal' ? 'primary' : 'info'

interface SupplierDraft {
  username: string
  nickName: string
  password: string
  costPrice?: number | null
  salePrice?: number | null
  supplierGroupId?: number
}

const utf8 = new TextEncoder()
const make = useForm<SupplierDraft>({
  defaultModel: () => ({ username: '', nickName: '', password: '' }),
  rules: computed(() => ({
    username: [{
      required: true,
      validator: (_rule: unknown, value: string) => {
        const size = utf8.encode(value.trim()).length
        return (size >= 3 && size <= 64) || new Error(t('nasub.users.createUsernameInvalid'))
      },
      trigger: 'blur'
    }],
    nickName: [{ required: true, whitespace: true, message: t('nasub.users.displayNameRequired'), trigger: 'blur' }],
    password: [{
      required: true,
      validator: (_rule: unknown, value: string) => {
        const size = utf8.encode(value).length
        return (size >= 6 && size <= 72) || new Error(t('nasub.users.createPasswordInvalid'))
      },
      trigger: 'blur'
    }]
  })),
  submit: model => createSupplier({
    ...model,
    username: model.username.trim(),
    nickName: model.nickName.trim(),
    supplierGroupId: model.supplierGroupId ?? 0,
    level: 2
  }),
  successMessage: () => t('common.addSuccess'),
  onSuccess: refreshSuppliers
})

function generateSupplierPassword() {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_'
  const bytes = crypto.getRandomValues(new Uint8Array(20))
  return Array.from(bytes, byte => alphabet[byte % alphabet.length]).join('')
}

function openCreate() {
  make.openCreate({ password: generateSupplierPassword() })
  void loadSupplierGroups()
}

// Account details can be edited without changing the supplier family.
const edit = reactive({
  visible: false, loading: false,
  model: { id: 0, username: '', nickName: '', password: '' }
})
const editReady = computed(() =>
  edit.model.nickName.trim() !== '' &&
  (edit.model.password === '' || edit.model.password.length >= 6))

const openEdit = (row: SupplierView) => {
  edit.model = {
    id: row.userId,
    username: row.username,
    nickName: row.nickName,
    password: ''
  }
  edit.visible = true
}

const editRun = async() => {
  edit.loading = true
  try {
    await updateSupplier(edit.model.id, {
      nickName: edit.model.nickName.trim(),
      password: edit.model.password || undefined,
      level: 0
    })
    ElMessage.success(t('common.editSuccess'))
    edit.visible = false
    await table.getList()
  } finally {
    edit.loading = false
  }
}

// ── 登记结账（按批次账单勾选；应付 = 出账时冻结的面额 × 折扣） ────────
const settle = reactive({
  visible: false, loading: false, userId: 0, level: 1,
  model: {
    amountUsd: 0, note: '', paidAt: undefined as string | undefined,
    // 美元兑人民币汇率（默认 6.7）：支付金额 = 应付合计 ÷ 汇率
    exchangeRate: 6.7
  }
})
// 按账单勾选结算：金额随勾选的应付合计联动
const settleItems = ref<SettleBillsResp | null>(null)
const itemsTable = ref()
const checkedRows = ref<SettleBillRow[]>([])
// 弹窗账单表：过滤 + 服务端分页；勾选跨页保留（reserve-selection）
const itemRows = computed(() => settleItems.value?.bills ?? [])
const itemQuery = reactive({
  label: '', type: undefined as number | undefined,
  page: 1, pageSize: 10
})
const checkedPayable = computed(() =>
  checkedRows.value.reduce((s, r) => s + Number(r.payableUsd || 0), 0))
const checkedCny = computed(() => checkedRows.value.reduce((sum, bill) => sum + Number(bill.payableCny || 0), 0))
// 面额合计（美元，面额口径）：确认页展示用（随流水冻结的值由服务端从账单算出）
const checkedFace = computed(() =>
  checkedRows.value.reduce((s, r) => s + Number(r.faceUsd || 0), 0))
const onItemsSel = (rows: SettleBillRow[]) => { checkedRows.value = rows }
/** 清空勾选：el-dialog 不销毁内容 + reserve-selection 会把上一轮勾选留到
 *  下次打开/过滤之后，计数与可见行对不上；每次打开、每次改过滤都从干净
 *  状态开始（翻页保留勾选不受影响，那是用户自己的选择）。 */
const clearItemsSelection = async() => {
  await nextTick()
  checkedRows.value = []
  itemsTable.value?.clearSelection()
}
const searchItems = () => {
  itemQuery.page = 1
  void clearItemsSelection()
  void loadItems()
}
const onItemsPage = ({ page, limit }: { page: number; limit: number }) => {
  itemQuery.page = page
  itemQuery.pageSize = limit
  void loadItems()
}
const loadItems = async(): Promise<SettleBillsResp | null> => {
  if (!settle.userId) return null
  const res = await listSettleItems(settle.userId, {
    label: itemQuery.label.trim() || undefined,
    type: itemQuery.type || undefined,
    pageIndex: itemQuery.page, pageSize: itemQuery.pageSize
  })
  settleItems.value = res.data ?? null
  return settleItems.value
}
const typeOptions = CHANNEL_TYPE_CATALOG.map(ct => ({ value: ct.id, label: ct.name }))
const openSettle = async(row: SupplierView) => {
  settle.userId = row.userId
  settle.level = row.level
  settle.model = { amountUsd: 0, note: '', paidAt: undefined, exchangeRate: 6.7 }
  settle.visible = true
  settleConfirm.visible = false
  settleItems.value = null
  checkedRows.value = []
  itemQuery.label = ''
  itemQuery.type = undefined
  itemQuery.page = 1
  try {
    // 账单表（第一页）：该供应商家族的全部未结算批次账单。
    // 打开即清空全部勾选：内容不随弹窗销毁且 reserve-selection 会留下上一
    // 轮的选择，旧的"默认全选"在重开时会把它反选掉（全选状态来回翻转）。
    await loadItems()
    await clearItemsSelection()
  } catch {
    // interceptor 已提示；弹窗仍可手工录金额
  }
}

// ── 第二步：结算确认（结算金额 = 勾选应付合计；支付金额 = 合计 ÷ 汇率，
//    汇率默认 6.7，金额允许修改） ────────────────────────────────────
const settleConfirm = reactive({
  visible: false, billCount: 0,
  autoAmount: 0, cnyAmount: 0
})
// 自动支付金额：应付合计 ÷ 汇率（保留两位小数）
const autoPayment = computed(() => {
  const rate = Number(settle.model.exchangeRate) || 6.7
  return settleConfirm.autoAmount / rate + settleConfirm.cnyAmount / rate
})
const applyAutoPayment = () => {
  settle.model.amountUsd = Number(autoPayment.value.toFixed(2))
}
// 汇率是自动金额的一部分：改汇率即按当前汇率重算（仍可手动再改）
watch(() => settle.model.exchangeRate, applyAutoPayment)

const openSettleConfirm = () => {
  settleConfirm.billCount = checkedRows.value.length
  // 应付合计 = 所选账单的面额×折扣之和（结算金额合计，5 位精度）
  settleConfirm.autoAmount = Number(checkedPayable.value.toFixed(5))
  settleConfirm.cnyAmount = checkedCny.value
  settle.model.exchangeRate = 6.7
  applyAutoPayment()
  settleConfirm.visible = true
}

const settleRun = async() => {
  settle.loading = true
  try {
    // 消耗与面额不传：服务端从勾选账单的冻结值算出并随流水冻结
    await recordSettlement(settle.userId, {
      amountUsd: settle.model.amountUsd,
      exchangeRate: Number(settle.model.exchangeRate) || 6.7,
      note: settle.model.note,
      paidAt: settle.model.paidAt ? Number(settle.model.paidAt) : undefined,
      billIds: checkedRows.value.map(r => r.billId)
    })
    ElMessage.success(t('common.addSuccess'))
    // 结算完成：两步弹窗都关掉（确认页不关会叠在列表上）
    settleConfirm.visible = false
    settle.visible = false
    await table.getList()
  } finally {
    settle.loading = false
  }
}

// ── 结账记录（该供应商的全部流水，时间过滤 + 分页） ────────────────
const day = 86400
const payments = reactive<{ visible: boolean; range: [string, string]; userId: number }>({
  visible: false, range: ['0', '0'], userId: 0
})
const paymentsWho = ref('')
const paymentsSumUsd = ref(0)

const paymentsTitle = computed(() => {
  const who = paymentsWho.value
  return who ? `${t('nasub.users.payments')} · ${who}` : t('nasub.users.payments')
})

// ProTable 驱动（服务端分页）：userId 与时间范围在打开时定，api 闭包读取
const paymentsTable = useTable<SettlementRow, Record<string, never>>({
  api: async q => {
    const res = await listSettlements(payments.userId, {
      start: payments.range[0], end: payments.range[1],
      pageIndex: q.pageIndex, pageSize: q.pageSize
    })
    paymentsSumUsd.value = Number(res.data?.sumUsd ?? 0)
    return res
  },
  idKey: 'id',
  defaultQuery: () => ({}),
  immediate: false
})

// 净额 = 金额 − 已冲销合计；补记 = 期间时间 ≠ 录入时间
const netOf = (row: SettlementRow) => Number(row.amountUsd || 0) - Number(row.reversed || 0)
const isBackfilled = (row: SettlementRow) =>
  Number(row.paidAt || 0) > 0 && Math.abs(Number(row.paidAt) - Number(row.createdAt)) >= 60

const openPayments = (row: SupplierView) => {
  paymentsWho.value = row.username
  payments.userId = row.userId
  payments.range = [String(Math.floor(Date.now() / 1000 - 30 * day)), String(Math.floor(Date.now() / 1000))]
  payments.visible = true
  void paymentsTable.search()
}

// ── 结账明细弹窗（点击流水时间打开）：这笔结账覆盖了哪些批次账单 ────────
const detail = reactive<{ visible: boolean; row: SettlementRow | null }>({ visible: false, row: null })

// ── 名下批次弹窗（渠道管理）：按该供应商 user_id 取上号主表（总代由后端
//    按家族展开，与行的家族合计同口径）；点标识进批次明细看子表渠道 ──
const sup = reactive<{ visible: boolean; supplier: SupplierView | null }>({ visible: false, supplier: null })

const openSup = (row: SupplierView) => {
  sup.supplier = row
  sup.visible = true
}

// 结账明细的明细表、分页与口径说明都在共享组件 SettlementDetailDialog 里
const openDetail = (row: SettlementRow) => {
  detail.row = row
  detail.visible = true
}

// ── 账单渠道消耗明细弹窗：登记结账弹窗的账单日点击展开；结账明细里的
//    批次行（bill-open 事件）同样可开，userId 取该供应商 ──
const billDetail = reactive<{ visible: boolean; userId: number; bill: SettleBillRow | null }>(
  { visible: false, userId: 0, bill: null }
)

const openBillDetail = (row: SettleBillRow) => {
  billDetail.userId = settle.userId
  billDetail.bill = row
  billDetail.visible = true
}

const openDetailItem = (item: SettlementItemRow) => {
  if (!item.billId) return
  billDetail.userId = payments.userId
  billDetail.bill = {
    billId: item.billId, billDate: item.billDate || '', supplyId: item.supplyId || 0,
    label: item.name || '', type: item.type || 0, groupId: 0, group: item.group || '',
    faceUsd: item.faceUsd, rate: item.rate, payableUsd: item.payableUsd, payableCny: item.payableCny
  }
  billDetail.visible = true
}
</script>

<style lang="scss" scoped>
.supplier-accounts-panel {
  :deep(.page-container__body) {
    min-height: calc(100vh - 130px);
    border-color: var(--ga-border-light);
    border-radius: 14px;
  }
}

.suppliers-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 12px 16px;
  margin-bottom: 16px;

  h1 { margin: 0; color: var(--ga-text-1); font-size: 22px; font-weight: 650; line-height: 32px; }
}

.suppliers-header-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  margin-left: auto;
  max-width: 100%;
}
.suppliers-header-actions .el-button + .el-button { margin-left: 0; }
.suppliers-header-actions i { font-size: 16px; }
.suppliers-header-actions > .el-button i { margin-right: 6px; }
.supplier-group-filter { width: 148px; }
.supplier-status-filter { width: 118px; }
.supplier-keyword { width: clamp(204px, 16vw, 280px); max-width: 100%; }
.supplier-keyword :deep(.el-input-group__append) { padding: 0; }
.supplier-keyword :deep(.el-input-group__append .el-button) { width: 34px; margin: 0; }
.supplier-money { font-variant-numeric: tabular-nums; color: var(--ga-text-1); }
.supplier-stats-hint { margin: 16px 0 0; color: var(--ga-text-3); font-size: 12px; line-height: 1.7; }
.supplier-group-intro { margin: 0 0 18px; }
.supplier-group-form { margin-top: 18px; }
.supplier-group-editor { display: flex; width: 100%; gap: 8px; }
.supplier-group-editor .el-input { flex: 1; min-width: 0; }
.supplier-group-editor .el-button + .el-button { margin-left: 0; }
.supplier-group-list { min-height: 90px; max-height: 320px; overflow-y: auto; }
.supplier-group-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 14px 0; border-bottom: 1px solid var(--ga-border-light); }
.supplier-group-row strong { display: block; overflow-wrap: anywhere; color: var(--ga-text-1); font-size: 14px; line-height: 20px; }
.supplier-group-row span { display: block; margin-top: 4px; color: var(--ga-text-3); font-size: 12px; }
.supplier-group-dropdown, .supplier-group-link { max-width: 100%; }
.supplier-group-link :deep(> span) { min-width: 0; }
.supplier-group-link-label { overflow: hidden; text-overflow: ellipsis; }
.supplier-group-picker { width: 100%; }
.supplier-rate-link { display: inline-grid; max-width: 100%; gap: 4px; color: var(--el-color-primary); font-variant-numeric: tabular-nums; }
.supplier-default-quote { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 6px; white-space: normal; overflow-wrap: anywhere; }
.supplier-default-quote strong { font-weight: 600; }
.supplier-rate-link:hover, .supplier-rate-link:focus-visible { text-decoration: underline; }

:global(.supplier-create-dialog) { max-width: min(520px, calc(100vw - 32px)); }

.supplier-create-prices { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.supplier-create-prices :deep(.el-form-item) { margin-bottom: 0; }
.supplier-create-prices :deep(.el-input-number) { width: 100%; }
.supplier-create-prices :deep(.el-input__inner) { text-align: start; }
.supplier-create-price-hint { margin: 6px 0 18px; }
.supplier-create-generate { margin-top: 6px; }
.supplier-create-generate i { margin-inline-end: 4px; }

:global(.supplier-group-options.el-popper) {
  min-width: 156px;
  max-width: min(280px, calc(100vw - 24px));
  border-radius: 10px;
  background: var(--ga-bg-elevated);
  box-shadow: var(--ga-shadow-lg);
}

:global(.supplier-group-options .el-dropdown-menu) {
  padding: 5px;
  border-radius: inherit;
  background: transparent;
}

:global(.supplier-group-options .el-dropdown-menu__item) {
  position: relative;
  justify-content: center;
  min-height: 34px;
  box-sizing: border-box;
  padding: 6px 28px;
  border-radius: 6px;
  line-height: 1.45;
  text-align: center;
  white-space: normal;
}

:global(.supplier-group-options .supplier-group-option-label) {
  overflow-wrap: anywhere;
}

:global(.supplier-group-options .el-dropdown-menu__item[aria-current='true']) {
  background: var(--el-color-primary-light-9);
  color: var(--ga-text-1);
  font-weight: 600;
}

:global(.supplier-group-options .ri-check-line) {
  position: absolute;
  inset-inline-end: 10px;
  top: 50%;
  transform: translateY(-50%);
  margin: 0;
}

@media (max-width: 600px) {
  .suppliers-header-actions { justify-content: flex-start; width: 100%; }
  .supplier-group-filter, .supplier-status-filter { flex: 1; min-width: 0; }
  .supplier-keyword { width: 100%; }
  .supplier-group-editor { flex-wrap: wrap; }
  .supplier-group-editor .el-input { flex-basis: 100%; }
}

.hint { margin-bottom: 12px; }

.form-hint { color: var(--el-text-color-secondary); font-size: 12px; line-height: 1.5; }

.recon-card { margin-bottom: 16px; }

// 汇率框不占整行（el-form-item 内默认会被 input-number 撑开）
.rate-input { width: 180px; }

// 冲销行金额与标签
.amt-reversal { color: var(--el-color-danger); }

.rev-tag { margin-left: 6px; }

.time-link { font-weight: 500; }

// 账单行里批次 id 的灰色附注
.sub-id {
  margin-left: 4px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

// 按批次账单勾选结算
.items-box {
  margin-bottom: 14px;
  padding: 8px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--ga-radius-sm);
}

.items-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 6px;
}

// 弹窗过滤条：名称输入与两个下拉各占固定宽，避免 el-input 撑满整行
.filter-name { width: 180px; }

.filter-select { width: 180px; }

// 类型筛选下拉与子供应商行的「由总代代结」提示
.level-select { width: 140px; }

.settle-footer-hint { margin-right: 12px; }

// 窗口合计（footer 槽，与分页同卡片；settlement-log 同款右对齐）
.payments-total {
  padding: 2px 0;
  font-size: 13px;
  text-align: right;
}
</style>
