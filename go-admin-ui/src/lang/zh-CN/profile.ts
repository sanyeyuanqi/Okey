export default {
  password: {
    title: '修改密码',
    hint: '请输入原密码和新密码。修改成功后，需要使用新密码重新登录。',
    old: '原密码',
    oldPlaceholder: '请输入原密码',
    new: '新密码',
    newPlaceholder: '请输入 6–20 位新密码',
    confirm: '确认新密码',
    confirmPlaceholder: '请再次输入新密码',
    submit: '确认修改',
    success: '密码修改成功，请使用新密码重新登录',
    rules: {
      oldRequired: '原密码不能为空',
      newRequired: '新密码不能为空',
      length: '密码长度为 6–20 个字符',
      sameAsOld: '新密码不能与原密码相同',
      confirmRequired: '请再次输入新密码',
      mismatch: '两次输入的新密码不一致'
    }
  }
}
