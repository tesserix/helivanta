# Shared state ownership

The development state bucket and state KMS key are owned by
`tesserix/aws-foundation`, in `state/development/`. This product directory is
retired and contains no runnable Terraform configuration. The existing remote
state key remains `helivanta/development/bootstrap.tfstate`; its historical name
does not make the shared backend disposable during product cleanup.

Do not run Terraform teardown here. Roamie, Mark8ly and foundation states rely
on the retained backend and key.
