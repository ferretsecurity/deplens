resource app 'Microsoft.Graph/applications@v1.0' existing = {
  uniqueName: 'example'
}
resource recipe 'Radius.Core/recipePacks@2025-08-01-preview' existing = {
  name: 'example'
}
