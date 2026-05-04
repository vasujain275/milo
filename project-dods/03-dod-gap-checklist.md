# DoD Gap Checklist

Status key:
- ✅ done
- 🟡 partial
- ❌ missing
- ❓ verify

## 1. Functional completeness
- 🟡 Main shell, onboarding, Discover, Library, Profile exist
- ✅ Main graded flow chosen: onboarding → Discover → title actions
- ✅ Discover title actions are considered real/submission-ready
- 🟡 Need final pass on any remaining dead ends, invalid input, empty states outside the completed slices
- 🟡 Need final no-internet/offline behavior validation; network-vs-auth classification is fixed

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
- ❌ Need real cached/offline support; status plumbing is done but persistence/served-from-cache behavior is still missing
- ❓ Need clear report explanation of data flow

## 6. Custom logic
- ✅ Recommendation/personalization logic exists
- ❌ Need report explanation of custom logic
- ❓ Need evidence/demo path for testing this logic

## 7. Data visualization / insight layer
- ❌ Real visualization still needs to be added
- ❌ Need to explain what insight it gives the user

## 8. Testing & validation
- ❌ Flutter widget tests not confirmed
- ❌ Flutter integration tests not confirmed
- ❌ Manual testing scenarios not documented yet
- 🎯 Goal: do both if possible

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

1. offline/cached support
2. real visualization
3. tests
4. icon + splash
5. README/report/disclosure
6. APK generation
