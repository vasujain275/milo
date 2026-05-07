# DoD Gap Checklist

Status key:
- ✅ done
- 🟡 partial
- ❌ missing
- ❓ verify

## 1. Functional completeness
- ✅ Main shell, onboarding, Discover, Library, Profile exist; durable offline snapshot fallbacks now exist in Discover/Profile/Library/title detail with stale UI labeling; Profile now has a meaningful taste mix visualization
- ✅ Main graded flow chosen: onboarding → Discover → title actions
- ✅ Discover title actions are considered real/submission-ready
- 🟡 Need final pass on any remaining dead ends, invalid input, empty states outside the completed slices
- 🟡 Need final no-internet/offline behavior validation; network-vs-auth classification is fixed, but chat stays excluded from offline scope

## 2. Meaningful extensions
- ✅ At least 2 strong extension candidates exist
- ❌ Need final report wording and justification for chosen 2 extensions

## 3. UI/UX customization
- ✅ Custom theme/color/typography direction exists
- ✅ Custom reusable components exist
- ✅ Micro-interactions/animations exist
- ❌ Icon redesign needed
- ❌ Splash redesign needed
- ❓ Need final check that app does not feel template-like

## 4. State management architecture
- ✅ Riverpod accepted
- ✅ Clear architecture separation appears present
- ❓ Need documentation section explaining state management

## 5. Backend & data handling
- ✅ Custom backend acceptable and approved
- ✅ Structured backend/data architecture exists
- ✅ Durable cached/offline support now exists in Discover/Profile/Library/title detail via app-support JSON storage and network-failure fallback; chat remains excluded from offline scope
- ❓ Need clear report explanation of data flow

## 6. Custom logic
- ✅ Recommendation/personalization logic exists
- ❌ Need report explanation of custom logic
- ❓ Need evidence/demo path for testing this logic

## 7. Data visualization / insight layer
- ✅ Meaningful visualization now exists on Profile (taste mix visualization)
- ❓ Need to explain what insight it gives the user

## 8. Testing & validation
- ✅ Flutter widget tests confirmed; unit tests also exist under `app/test`
- ❓ Flutter integration tests not confirmed yet; optional if time allows
- ❌ Manual testing scenarios not documented yet
- 🎯 Goal: cover core flows with unit/widget tests and add integration tests if time allows

## 9. Performance optimization
- 🟡 Architecture suggests decent performance
- ❓ Need explicit final check for lag, rebuilds, heavy assets

## 10. Deployment readiness
- ❌ Generate final Android APK
- ❌ Finalize app icon
- ❌ Finalize splash screen
- ❓ Verify naming consistency everywhere

## 11. Documentation
- ❌ Submission report not started
- ❌ Root README needs setup/features/screenshots
- ❌ Architecture diagram needed in README and report
- ❌ AI usage disclosure needed
- ❓ Challenges faced section still needed

## 12. GitHub quality
- ✅ Folder structure looks clean
- ❓ Commit quality should stay meaningful
- ❌ Root README still needs to become submission-ready

## Biggest current blockers

1. icon + splash
2. README/report/disclosure
3. APK generation
4. manual validation docs
5. optional integration tests
