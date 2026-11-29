import { Controller, Get, Post, Body, Param } from '@nestjs/common';
import { HealthCheck } from '@nestjs/terminus';
import { ConfigService } from '@nestjs/config';

@Controller('orders')
export class OrdersController {
  constructor(private readonly config: ConfigService) {}

  @Get()
  list() {
    return this.config.get('ORDERS_PAGE_SIZE');
  }

  @Get(':id')
  find(@Param('id') id: string) {}

  @Post()
  create(@Body() body: unknown) {}
}

@Controller()
export class HealthController {
  @Get('health')
  @HealthCheck()
  check() {}
}
