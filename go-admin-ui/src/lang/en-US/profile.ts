export default {
  password: {
    title: 'Change Password',
    hint: 'Enter your current and new passwords. Sign in again with the new password after saving.',
    old: 'Current Password',
    oldPlaceholder: 'Enter your current password',
    new: 'New Password',
    newPlaceholder: 'Enter a new password of 6–20 characters',
    confirm: 'Confirm New Password',
    confirmPlaceholder: 'Enter your new password again',
    submit: 'Change Password',
    success: 'Password changed. Please sign in with your new password.',
    rules: {
      oldRequired: 'Current password is required',
      newRequired: 'New password is required',
      length: 'Password must be 6–20 characters long',
      sameAsOld: 'New password must differ from your current password',
      confirmRequired: 'Please enter the new password again',
      mismatch: 'The new passwords do not match'
    }
  }
}
