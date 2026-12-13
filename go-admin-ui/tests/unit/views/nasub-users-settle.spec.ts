import { describe, it, expect, vi, beforeEach, beforeAll } from 'vitest'
import { mount, flushPromises, type DOMWrapper } from '@vue/test-utils'
import { defineComponent, nextTick } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus, { ElMessage } from 'element-plus'
import { i18n } from '@/lang'
import Users from '@/views/nasub/users/index.vue'

/**
 * 供应商管理页的「登记结账」：弹窗列的是该供应商家族未结算的批次账单
 * （上传批次 × 账单日），筛选走批次标识 / 渠道分类；勾选后登记
 * 结账只提交账单 id 与金额——消耗和面额由服务端从账单冻结值算出，前端不再
 * 传。ProTable 用行为替身（actions 槽给定一行供应商），两个子弹窗打桩。
 */

const t = (key: string, named?: Record<string, unknown>) =>
  (named ? i18n.global.t(key, named) : i18n.global.t(key))

type SettlePayload = Record<string, unknown>

const mocks = vi.hoisted(() => ({
  listSuppliers: vi.fn(),
  createSupplier: vi.fn(),
  updateSupplier: vi.fn(),
  recordSettlement: vi.fn<(id: number, data: SettlePayload) => Promise<unknown>>(
    async() => ({ code: 200, data: null })),
  listSettlements: vi.fn(),
  listSettleItems: vi.fn(),
  listSettleBillChannels: vi.fn(async() => ({ code: 200, data: [] }))
}))

vi.mock('@/api/nasub', () => mocks)
vi.mock('@/api/nasub/supplier-groups', () => ({
  listSupplierGroups: vi.fn(async() => ({ code: 200, data: [] })),
  assignSupplierGroup: vi.fn(), createSupplierGroup: vi.fn(), updateSupplierGroup: vi.fn()
}))
vi.mock('element-plus', async importOriginal => ({
  ...(await importOriginal<typeof import('element-plus')>()),
  ElMessage: { error: vi.fn(), success: vi.fn(), warning: vi.fn() }
}))

const supplier = {
  userId: 7, username: 'sup_a', nickName: '供应商A', status: '2', createBy: 0,
  roleId: 3, roleKey: 'nasub_portal', roleName: '供应商',
  level: 2, madeAt: 1700000000, channels: 2
}

const bill = {
  billId: 11, billDate: '2026-12-04', supplyId: 17, label: '客户A', type: 1,
  groupId: 3, group: '大厂A', channelCount: 3, faceUsd: 0.3, rate: 0.5, payableUsd: 0.15
}

// Keep a component reference so queries for this stub return a VueWrapper,
// rather than the DOM-or-component union returned by a CSS selector.
const ProTableStub = defineComponent({
  name: 'SupplierAccountsTableStub',
  props: ['table', 'panels'],
  computed: { row: () => supplier },
  template: '<div class="protable-stub"><slot name="actions" :row="row" /></div>'
})

beforeAll(() => {
  if (!('ResizeObserver' in globalThis)) {
    globalThis.ResizeObserver = class {
      observe() { /* noop */ }
      unobserve() { /* noop */ }
      disconnect() { /* noop */ }
    }
  }
  if (!window.matchMedia) {
    window.matchMedia = ((query: string) => ({
      matches: false, media: query, onchange: null,
      addListener() {}, removeListener() {},
      addEventListener() {}, removeEventListener() {},
      dispatchEvent() { return false }
    })) as unknown as typeof window.matchMedia
  }
})

function mountPage() {
  return mount(Users, {
    global: {
      plugins: [createPinia(), ElementPlus],
      directives: { permisaction: {}},
      stubs: {
        teleport: true,
        ProTable: ProTableStub,
        SupplierSuppliesDialog: true,
        SettlementDetailDialog: true,
        SettleBillChannelsDialog: true,
        Pagination: true,
        // 真 el-select 在 jsdom 里递归更新到爆栈（见 TemplatesPanel.spec 同款替身）
        'el-select': { props: ['modelValue', 'placeholder', 'clearable', 'filterable'], template: '<div class="select-stub" />' },
        'el-option': { props: ['label', 'value'], template: '<div class="option-stub">{{ label }}</div>' },
        'el-date-picker': true
      }
    }
  })
}

const findBtn = (wrapper: ReturnType<typeof mountPage> | DOMWrapper<Element>, text: string) =>
  wrapper.findAll('button').find(b => b.text().includes(text))

/** 点「登记结账」打开第一步弹窗，回它的根节点。 */
async function openSettle(wrapper: ReturnType<typeof mountPage>) {
  await findBtn(wrapper, t('nasub.users.settle'))!.trigger('click')
  await flushPromises()
  return wrapper.find('.el-dialog')
}

/** 挂载并等首屏请求落地。 */
async function mountReady() {
  const wrapper = mountPage()
  await flushPromises()
  return wrapper
}

describe('供应商管理 · 账户维护和登记结账', () => {
  beforeEach(() => {
    mocks.listSuppliers.mockReset().mockResolvedValue({ code: 200, data: { list: [supplier], count: 1 }})
    mocks.listSettleItems.mockReset().mockResolvedValue({
      code: 200, data: { count: 1, pageIndex: 1, pageSize: 10, faceTotal: 0.3, payableTotal: 0.15, bills: [bill] }
    })
    mocks.recordSettlement.mockClear()
    mocks.createSupplier.mockReset().mockResolvedValue({ code: 200, data: { id: 8 }})
    mocks.updateSupplier.mockReset().mockResolvedValue({ code: 200, data: null })
    vi.mocked(ElMessage.success).mockClear()
  })

  it('供应商管理只查询供应商，重置搜索后仍保留服务端角色筛选', async() => {
    const wrapper = mountPage()
    await flushPromises()

    expect(mocks.listSuppliers).toHaveBeenCalledWith(expect.objectContaining({ level: 2, includeStats: true, pageIndex: 1 }))
    expect(wrapper.find('.page-container').exists()).toBe(true)
    expect(wrapper.find('.level-select').exists()).toBe(false)
    const list = wrapper.getComponent(ProTableStub)
    expect(list.props('panels')).toBe(false)
    list.props('table').query.keyword = 'test'
    await list.props('table').resetQuery()
    expect(mocks.listSuppliers).toHaveBeenLastCalledWith(expect.objectContaining({ level: 2, keyword: undefined, pageIndex: 1 }))
  })

  it('创建供应商可重新生成密码，也可提交手动填写的密码', async() => {
    const wrapper = mountPage()
    await flushPromises()
    await findBtn(wrapper, t('nasub.users.createTitle'))!.trigger('click')
    await flushPromises()
    const dialog = wrapper.find('.el-dialog')
    expect(dialog.find('.el-radio-group').exists()).toBe(false)
    const password = dialog.get<HTMLInputElement>('input[type="password"]')
    const initialPassword = password.element.value
    expect(initialPassword).toMatch(/^[A-Za-z0-9_-]{20}$/)
    await findBtn(dialog, t('nasub.users.generatePassword'))!.trigger('click')
    expect(password.element.value).not.toBe(initialPassword)
    const inputs = dialog.findAll('input')
    await inputs[0].setValue('supplier_new')
    await inputs[1].setValue('Supplier')
    await password.setValue('supplier-test-password')
    await findBtn(dialog, t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()

    expect(mocks.createSupplier).toHaveBeenCalledWith({
      username: 'supplier_new', nickName: 'Supplier', level: 2, supplierGroupId: 0, password: 'supplier-test-password'
    })
  })

  it('修改账号信息不更换角色或供应商归属', async() => {
    const wrapper = await mountReady()
    await findBtn(wrapper, t('common.edit'))!.trigger('click')
    await flushPromises()
    const dialog = wrapper.find('.el-dialog')
    expect(dialog.find('.el-radio-group').exists()).toBe(false)
    await findBtn(dialog, t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()

    expect(mocks.updateSupplier).toHaveBeenCalledWith(7, {
      nickName: '供应商A', password: undefined, level: 0
    })
  })

  it('打开即按批次账单拉未结算清单，筛选参数用后端 form 标签', async() => {
    const wrapper = await mountReady()

    const dlg = await openSettle(wrapper)
    expect(mocks.listSettleItems).toHaveBeenCalledWith(7, {
      label: undefined, type: undefined, pageIndex: 1, pageSize: 10
    })
    const text = dlg.text()
    // 一行是一个上传批次：标识带 #批次 id、渠道分类按目录显示名字
    expect(text).toContain(t('nasub.users.checkedOf', { checked: 0, total: 1 }))
    expect(text).toContain('客户A')
    expect(text).toContain('#17')
    expect(text).toContain('OpenAI')
    expect(text).not.toContain('大厂A')
    expect(text).toContain('2026-12-04')
    expect(text).toContain('0.30000')
    expect(text).toContain('0.15000')
  })

  it('按批次标识筛选：回第一页重查，参数名是 label', async() => {
    const wrapper = await mountReady()
    await openSettle(wrapper)
    mocks.listSettleItems.mockClear()

    const input = wrapper.find('.filter-name input')
    await input.setValue('客户')
    await input.trigger('change')
    await flushPromises()

    expect(mocks.listSettleItems).toHaveBeenCalledWith(7, {
      label: '客户', type: undefined, pageIndex: 1, pageSize: 10
    })
  })

  it('将元/刀应付按汇率折为美元一次，再加上原折扣公式的结果', async() => {
    const mixed = { ...bill, payableUsd: 13.4, payableCny: 20.1 }
    mocks.listSettleItems.mockResolvedValue({ code: 200, data: {
      count: 1, pageIndex: 1, pageSize: 10, faceTotal: bill.faceUsd, payableTotal: 13.4, payableCnyTotal: 20.1, bills: [mixed]
    }})
    const wrapper = await mountReady()
    const dialog = await openSettle(wrapper)
    expect(dialog.text()).toContain('$13.40000 + ¥20.10000')
    wrapper.getComponent({ name: 'ElTable' }).vm.$emit('selection-change', [mixed])
    await nextTick()
    await findBtn(wrapper, t('nasub.users.settleSelected'))!.trigger('click')
    await flushPromises()
    const confirm = wrapper.findAll('.el-dialog').at(-1)!
    expect(confirm.text()).toContain('$13.40000 + ¥20.10000')
    await findBtn(wrapper, t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()
    expect(mocks.recordSettlement).toHaveBeenCalledWith(7, expect.objectContaining({ amountUsd: 5, billIds: [11] }))
  })

  it('勾选账单后登记结账：只提交账单 id 与金额，不传消耗/面额', async() => {
    const wrapper = await mountReady()
    await openSettle(wrapper)
    // 没勾选时「结算所选」不可点
    const settleBtn = findBtn(wrapper, t('nasub.users.settleSelected'))!
    expect(settleBtn.attributes('disabled')).toBeDefined()

    // 勾选一条账单：账单表发出 selection-change（与点选勾选框同一条路径）
    const table = wrapper.findComponent({ name: 'ElTable' })
    expect(table.props('rowKey')).toBe('billId')
    table.vm.$emit('selection-change', [bill])
    await nextTick()
    await flushPromises()

    await findBtn(wrapper, t('nasub.users.settleSelected'))!.trigger('click')
    await flushPromises()
    // 确认页：账单数、勾选的面额与应付合计
    const dialogs = wrapper.findAll('.el-dialog')
    const confirm = dialogs[dialogs.length - 1].text()
    expect(confirm).toContain(t('nasub.users.settleBills'))

    vi.mocked(ElMessage.success).mockClear()
    await findBtn(wrapper, t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()

    expect(mocks.recordSettlement).toHaveBeenCalledTimes(1)
    const [id, payload] = mocks.recordSettlement.mock.calls[0]
    expect(id).toBe(7)
    expect(payload).toMatchObject({ billIds: [11], exchangeRate: 6.7, note: '' })
    // 应付 0.15 ÷ 汇率 6.7，两位小数
    expect(payload.amountUsd).toBe(Number((0.15 / 6.7).toFixed(2)))
    expect(payload).not.toHaveProperty('usedUsd')
    expect(payload).not.toHaveProperty('settleUsd')
    expect(ElMessage.success).toHaveBeenCalled()
  })
})
