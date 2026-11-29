Rails.application.routes.draw do
  get "up" => "rails/health#show", as: :rails_health_check
  get "/readyz", to: "health#ready"

  namespace :api do
    scope "v1" do
      resources :orders, only: [:index, :show] do
        post "refund", to: "orders#refund"
      end
      get "status", to: "status#show"
    end
  end
end
