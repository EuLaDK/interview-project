const assert = require('node:assert/strict')

// 同一次审批前后切换，验证画布上的关系和跳转依据属于选中的需求版本。
module.exports = async function verifyGraph(page) {
  await page.locator('nav').getByText('知识图谱').click()
  await page.getByLabel('中心需求').selectOption('REQ-008')
  const canvas = page.locator('.knowledge-canvas')
  const choices = page.getByLabel('查看关联')
  await canvas.locator('.react-flow__edge').first().waitFor()
  await canvas.locator('.react-flow__node').filter({hasText:'REQ-012 v2'}).click()
  await page.getByText(/同组批准发布/).waitFor()
  assert.equal(await choices.locator('option').filter({hasText:'有效 · 实现'}).count(),1)
  await page.getByLabel('需求版本').selectOption('3')
  await canvas.locator('.react-flow__node').filter({hasText:'REQ-012 v1'}).waitFor()
  assert.equal(await choices.locator('option').filter({hasText:'实现'}).count(),0)
  const snapshot = choices.locator('option').filter({hasText:'历史 · 文档引用 · 需求引用测试'})
  await choices.selectOption(await snapshot.getAttribute('value'))
  await page.getByRole('link',{name:'打开依据'}).click()
  await page.locator('details[open] .rich-doc').getByText('新发邀请链接有效期为 7 天。').waitFor()
  await page.locator('main section > .rich-doc').getByText('新发邀请链接有效期为 24 小时。').waitFor()
}
