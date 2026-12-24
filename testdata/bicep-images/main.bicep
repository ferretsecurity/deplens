resource svc 'Microsoft.App/containerApps@2024-03-01' = {
  properties: {
    template: {
      containers: [
        {
          image: 'example/api:2'
        }
        {
          image: '${registry}/dynamic'
        }
      ]
      metadata: {
        image: 'wrong'
      }
    }
  }
}
